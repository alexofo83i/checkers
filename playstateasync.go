package main

import (
	"fmt" // [+] для fmt.Fprintf в прогресс-логе
	"log"
	"os" // [+] для os.Stdout
	"sync"
	"sync/atomic" // [+] для atomic.LoadInt32/StoreInt32
	"time"

	"golang.org/x/exp/maps"
)

// Параметры движка берутся изAppConfig.Engine (см. config.yaml).
// MAX_FINAL_QUEUE_SIZE вычисляется от числа воркеров.

const (
	// MAX_FINAL_QUEUE_SIZE — производная величина, не настраивается отдельно.
	// Оставляем как функцию, чтобы не зависеть от порядка инициализации.
	_ = iota // placeholder, чтобы блок const не был пустым
)

func maxFinalQueueSize() int {
	return AppConfig.Engine.MaxWorkers + 1
}

type WorkItem struct {
	workPlayState *PlayState
	deepLevel     int
}

func sendProducedPlayStates(deepLevel int, nextStates []*PlayState, chanWorkItemsConsumerQueue chan *WorkItem, chanWorkItemsProducerQueue chan *WorkItem) {
	for i := range nextStates {
		workItemNextLevel := WorkItem{
			workPlayState: nextStates[i],
			deepLevel:     deepLevel + 1,
		}
		if deepLevel > AppConfig.Engine.MaxLevel {
			chanWorkItemsConsumerQueue <- &workItemNextLevel
		} else {
			chanWorkItemsProducerQueue <- &workItemNextLevel
		}
	}
}

// logProgress раз в секунду перезаписывает последнюю строку в stdout,
// показывая текущий уровень и оставшееся время до deadline.
// Останавливается при закрытии stopCh.
//
// Текущий уровень берётся из атомарного счётчика (см. ниже), чтобы
// показывать реальный прогресс, а не статичный AppConfig.Engine.MaxLevel.
func logProgress(deadline time.Time, currentLevel *int32, stopCh <-chan struct{}) {
	const lineWidth = 80 // ширина для затирания хвоста

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	render := func() {
		remaining := time.Until(deadline)
		if remaining < 0 {
			remaining = 0
		}
		lvl := atomic.LoadInt32(currentLevel)
		line := fmt.Sprintf("level=%d, time remaining %s", lvl, remaining.Round(time.Millisecond))
		// \r — в начало строки, пробелы — затереть возможный хвост от прошлой (более длинной) строки.
		fmt.Fprintf(os.Stdout, "\r%-*s", lineWidth, line)
	}

	// Первый рендер сразу, чтобы не ждать секунду.
	render()

	for {
		select {
		case <-stopCh:
			// Затираем строку прогресса, чтобы не мешала последующим логам.
			fmt.Fprintf(os.Stdout, "\r%-*s\r", lineWidth, "")
			return
		case <-ticker.C:
			render()
		}
	}
}

func getNextLevelStep(playStateInit *PlayState) *PlayState {
	maxWorkers := AppConfig.Engine.MaxWorkers

	chanWorkItemsProducerQueue := make(chan *WorkItem, AppConfig.Engine.MaxProducerQueueSize)
	chanWorkItemsConsumerQueue := make(chan *WorkItem, AppConfig.Engine.MaxConsumerQueueSize)
	chanFinalPlayStatesQueue := make(chan *PlayState, maxFinalQueueSize())
	var wgFinish sync.WaitGroup
	var wgStart sync.WaitGroup

	// [+] общий дедлайн
	deadline := time.Now().Add(AppConfig.MaxTimeToWaitDuration())

	// [+] атомарный счётчик текущего уровня
	var currentLevel int32 = 1

	// [+] один общий логгер на движок
	stopLog := make(chan struct{})
	go logProgress(deadline, &currentLevel, stopLog)
	defer close(stopLog)

	// sizeMaxProducerQueue := len(chanWorkItemsProducerQueue)
	// sizeMaxConsumerQueue := len(chanWorkItemsConsumerQueue)
	// var sizeCurrProducerQueue, sizeCurrConsumerQueue int
	wgStart.Add(maxWorkers)
	for i := 1; i <= maxWorkers; i++ {
		wgFinish.Add(1)
		go func() {
			wgStart.Wait()
			var costBest int = 0
			var playStateBest *PlayState
			//timerProducers := time.NewTimer(AppConfig.MaxTimeToWaitDuration())
			timerProducers := time.NewTimer(time.Until(deadline))

			defer timerProducers.Stop()

			// Целевой игрок – тот, чей ход наступает после хода текущего (playStateInit.whodo)
			targetWhodo := convertWhoDo2WhoDoNext(playStateInit.whodo)

			for {
				select {
				case workItem := <-chanWorkItemsProducerQueue:
					// [+] обновляем текущий уровень для прогресс-лога
					if int32(workItem.deepLevel) > atomic.LoadInt32(&currentLevel) {
						atomic.StoreInt32(&currentLevel, int32(workItem.deepLevel))
					}

					// sizeCurrProducerQueue = len(chanWorkItemsProducerQueue)
					// if sizeCurrProducerQueue > sizeMaxProducerQueue {
					// 	sizeMaxProducerQueue = sizeCurrProducerQueue
					// }
					playStateFromQueue := workItem.workPlayState
					checkers := playStateFromQueue.getCheckersWhoDo(convertWhoDo2WhoDoNext(playStateFromQueue.whodo))
					allPossiblePlayStates := make([]*PlayState, 0, 16)
					for i := range checkers {
						somePossiblePlayStates := getPossiblePlayStates(playStateFromQueue, checkers[i], false, playStateFromQueue.level+1, nil)
						if len(somePossiblePlayStates) != 0 {
							allPossiblePlayStates = append(allPossiblePlayStates, somePossiblePlayStates...)
						}
					}
					playStateFromQueue.nextStates = allPossiblePlayStates
					playStore.Store(playStateFromQueue)

					sendProducedPlayStates(workItem.deepLevel, playStateFromQueue.nextStates, chanWorkItemsConsumerQueue, chanWorkItemsProducerQueue)

				case workItem := <-chanWorkItemsConsumerQueue:
					// sizeCurrConsumerQueue = len(chanWorkItemsConsumerQueue)
					// if sizeCurrConsumerQueue > sizeMaxConsumerQueue {
					// 	sizeMaxConsumerQueue = sizeCurrConsumerQueue
					// }
					// Рассматриваем только состояния после хода текущего игрока (ход перешёл к противнику)
					if workItem.workPlayState.whodo == targetWhodo {
						cost := workItem.workPlayState.Cost()
						if playStateBest == nil || cost < costBest {
							playStateBest = workItem.workPlayState
							costBest = cost
						}
					}

				case <-timerProducers.C:
					if playStateBest != nil {
						chanFinalPlayStatesQueue <- playStateBest
					}
					wgFinish.Done()
					return
				}
			}
		}()
		wgStart.Done()
	}

	wgStart.Wait()

	chanWorkItemsProducerQueue <- &WorkItem{
		workPlayState: playStateInit,
		deepLevel:     1,
	}

	wgFinish.Wait()

	close(chanWorkItemsProducerQueue)
	close(chanWorkItemsConsumerQueue)
	close(chanFinalPlayStatesQueue)

	if playStateInit.nextStates == nil {
		log.Default().Println("playStateInit.nextStates == nil")
		return nil
	}
	if len(playStateInit.nextStates) == 0 {
		log.Default().Println("len(playStateInit.nextStates) == 0")
		return nil
	}

	if len(chanFinalPlayStatesQueue) == 0 {
		log.Default().Println("len(chanFinalPlayStatesQueue) == 0 ")
		return nil
	}

	playStateBest := findIfKickStatesExistsBeforeOfBestState(playStateInit)
	if playStateBest == nil {
		log.Default().Println("findIfKickStatesExistsBeforeOfBestState returned nil")
		endStatesMap := make(map[int64]*PlayState, len(chanFinalPlayStatesQueue))
		for i := 0; i <= len(chanFinalPlayStatesQueue); i++ {
			endState := <-chanFinalPlayStatesQueue
			if endState != nil {
				_, isExist := endStatesMap[endState.Hashcode()]
				if !isExist {
					endStatesMap[endState.Hashcode()] = endState
				}
			}
		}
		endStatesSlice := maps.Values(endStatesMap)
		playStateBest = findBestOfEndStates(playStateInit, endStatesSlice)
		if playStateBest == nil {
			playStateBest = playStateInit.nextStates[0]
			log.Default().Println("ohh!! findBestOfEndStates returned nil, so getting playStateInit.nextStates[0]", playStateBest.ToString())
		} else {
			cState := playStateBest.packState()
			playStateBest = cState.unpackState()
			log.Default().Println("yeaahooo!! findBestOfEndStates returned ", playStateBest.ToString())
			// postgresql: here all calculated states should be stored into database from cache ( playstore )
			// so doing it in asynchronous mode: no matter to wait a storing into database
			go putStatesByParent(playStateInit, playStateInit.whodo, endStatesSlice)
		}
	}

	return playStateBest
}
