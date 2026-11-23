# Команды и камеры

Снято с `wtremotecontrol`, `/tbox/oemdata/trans.json` и живой сессии 20 октября 2026. `QueryVehicleInfo` выполнилась: ответ 200, `respStatus` 1, снимка состояния в ответе нет. `OpenTrunk` и `CloseTrunk` узнаны, но при питании не OFF ответ 1032 и текст «电源挡位不为OFF挡». `ControlPTSCmd` не слать: у него два значения `tBOXRemoteTrunk`, 2 и 1, направление не подписано. `DoorLockControl` не слать: `driverDoorLockStatus` 1 и 0, какое отпирает, не подписано. Кнопка дверей на странице — `UnlockDoor`.

Кнопки на `GET /`, все требуют подтверждение в браузере. Окна, сигнал и климат вечером только выложены, нажатием ещё не проверялись.

| кнопка | команда | тело |
| --- | --- | --- |
| открыть окна | `OpenWindow` | `openWindDeg` 11. Ранее зафиксировано: 98 и выше — открыть до конца, 5–12 — щель, 13–97 пишет `invalid` |
| проветрить | `WindowSlit` | без параметров. Та же щель, что `OpenWindow` с `openWindDeg` 5–12 |
| закрыть окна | `CloseWindow` | без параметров |
| открыть двери | `UnlockDoor` | без параметров. Это имя исполнителя, не `DoorLockControl` |
| погудеть | `RemoteSearchCar` | `echoHornTimes` 1 и `doubleTwinkleTimes` 1, один гудок и одна вспышка |
| климат 23° | `OpenAir`, сервис `AC_Service` | `airRunTime` 10, `airOption` 0, `airTemperature` 230, `airWind` 1, `frontDefrostStatus` 0, `airPurifierOpenOrClose` 0. Температура передаётся в десятых градуса. `airPurifierOpenOrClose` в таблице перевода записан константой 0 |
| выключить климат | `CloseAir` | без параметров |
| открыть / закрыть багажник | `OpenTrunk` / `CloseTrunk` | без параметров. Живой отказ — код 1032, пока питание не OFF |

## Камеры и голос с телефона

В приложении это не склеенная круговая картинка. На телефон приходят четыре отдельные камеры, между ними переключаются. На плате это камеры 0–3: все 1920x1440, `/dev/raite_ipc_0`…`3`. Камеры 4 и 5 другого размера, камера 6 меньше; в этот переключатель они не входят. В прошивке функция всё равно называется «360 live»: это имя набора обзорных камер, не склейка для телефона. В логе есть «右置摄像头异常» и «摄像头异常，直播功能开启失败» — живой показ не стартует, если камера неисправна.

Голос с микрофона телефона на внешний динамик машины в `wtremotecontrol` и `wttspClient` отдельной командой не назван. `vCall` здесь другой канал: входящий звонок, DTMF, удержание, состояния `VCALL_STATE_INCOMING` и `VCALL_STATE_ACTIVE`. Это не выкрик с телефона. Воспроизведение наружу делает голова после старта той же живой сессии (`cmdTrtc`): TBOX только даёт команду начать, сам звук не несёт. На порту 6688 слушает `wtremotecontrol` родительской Linux, голова к нему подключается. `com.incall.live` на этой прошивке не установлен. Живой обзор лежит внутри `com.changan.evs.appservice` (`dumps/live-apps/WT_TinnoveEvsService.apk`), пакет кода `com.changan.evs.live`. Кадры 0–3 отдаёт `camerabackendserver` на родительской плате; в облако их публикует уже голова. Байт `0x0E` строкой в apk не найден: короткий пакет TBOX голова принимает через SOA `soa_bridge_tboxserver` (`soaBridgeTboxServerServiceManager`), дальше `LiveManager`.

Нативный просмотр — команда в той же MQTT-сессии. Дамп dma-buf через gdb к этому пути не относится.

Снятый `WT_TinnoveEvsService.apk` (версия `1.0.0.901_gama`) содержит Tencent LiteAV: `libliteavsdk.so` и классы `com.tencent.liteav.trtc`. Старт комнаты пишет строки `TRTCCloud is init`, `enterRoom`, `enterRoom roomId is`, `sdkAppId`, `userSig`. Переключение камеры — `switchCamera`, в логе `cameraId` и `openCameraId`. Действия, которые разбирает `LiveManager`: `videoMonitorSwitch`, `videoMonitorReady`, `videoMonitorRecord`, `parkMonitorSwitch`. В тестовой строке `videoMonitorSwitch` поля такие: `switch`, `sign`, `roomId`, `camera`, `sharpness`, `videoType`. Картинку в MQTT этот код не кладёт: кадр уходит в комнату TRTC с головы. Рядом `AudioTrackManager` играет в `AudioTrack`, есть `event_outspeaker_sound_volume_changed` и `CarAudioManager`. Отдельного имени команды «микрофон телефона» нет: звук приходит как звук той же комнаты и играется этим треком.

`com.tencent.wcenter` — другой пакет, к этой комнате по строкам не привязан.

`Cnr_VideoMonitorSet` и `Cnr_VideoMonitorRecord` в `cmdAction` не читают кадр и не публикуют его в MQTT. Они делают три вещи:

- собирают пакет голове (`createDataToHu`, `huServer::sendToHu`), в логе это «Notify HU and MCU execute 360 function»;
- ставят задачу на CAN: `creator_remote_dis` / в соседнем пути `remote_detect`;
- проверяют передачу: `PowerStatusFeedback`, `RemoteStartReq`, `APAFcuntionOnOffSts`. Если не сходится, лог «360 live The power gear not meets the requirements».

Обратно в облако этот бинарник кладёт только статусное событие из `reqReportVideoMonitormodeEvent`: `service_code` = `VideoMonitorMode`, `event_code` = `VideoMonitor`, дальше объект `params`. Это не картинка.

Имени комнаты, `sdkAppId`, RTMP, FLV и m3u8 в `wtremotecontrol` нет. Класс живого обзора называется `cmdTrtc`: сам поток собирает голова, не процесс TBOX. Поэтому сентябрьский MQTT-лог и был телеметрией. Пока голова не снята, сервер может послать команду старта, но кадр принять некуда.

`takePhoto` и `photograph` устроены так же: пакет на голову, без байтов снимка. Отдельная команда `cmduploadFileDir` после успеха сообщает загрузку. Ссылка на файл собирается как `http://%s/huapi/api/hu/2.0/fileCenter/getUploadLinkByPath`. Это загрузка файла, не живой поток.

Локальные сокеты `/tmp/local_camera0`…`6` ждут dma-buf через `SCM_RIGHTS`. Заголовок запроса не дочитан. `cctcamera` и `instantcam` включаются от заднего хода.

Порог «ниже 20% зарядки видео не включается» в условии этих команд не найден. Число 20 в `cmdPhotograph::cmdExcuteCondition` — это счётчик повторов ожидания `wakeup`, не проценты. Единственная проверка SOC в этом файле сидит в `tspClient::preWakeup` и к камере не привязана: байт по смещению `+0x6b` сравнивается с `0x41`, второй байт `+0x6e` с `0x79`. В логе это «SOC is not enough, BCM_SOC:%d%, BCM_BattU:%d, ignore».

`CMD_3_10` держит таймер `avm_live_broadcast_callback` и снова шлёт `creator_remote_dis`. Кадра там тоже нет.

## Команды из trans.json

Имя ниже — это `command_code`. Сервис — `service_code`. Строка есть и в таблице перевода, и в исполнителе.

| команда | сервис | что известно |
| --- | --- | --- |
| `QueryVehicleInfo` | BDC_Service | запрос состояния, параметров нет |
| `RemoteSearchCar` | BDC_Service | `echoHornTimes`, `doubleTwinkleTimes`. Кнопка шлёт по 1 |
| `DoorLockControl` | BDC_Service | две записи, `driverDoorLockStatus` 1 и 0 |
| `OpenAir` | AC_Service | `airRunTime`, `airOption`, `airTemperature`, `airWind`, `frontDefrostStatus`, `airPurifierOpenOrClose`. Кнопка 23 °C шлёт 10, 0, 230, 1, 0, 0. |
| `CloseAir` | AC_Service | без параметров |
| `OpenClosePurifier` | BDC_Service | `airPurifierStatus`, `airRunTime` |
| `OpenWindow` | BDC_Service | `openWindDeg`. 100 — открыть до конца. 5–12 — щель. 13–97 голова не исполняет |
| `WindowSlit` | BDC_Service | проветривание, параметров нет |
| `CloseWindow` | BDC_Service | без параметров |
| `OpenEngine` | BDC_Service | `engineRunTime` |
| `CloseEngine` | BDC_Service | без параметров |
| `OpenDormer` | BDC_Service | `dormerPosition`, `skyWindowDegree` |
| `CloseDormer` | BDC_Service | без параметров |
| `OpenTrunk` | BDC_Service | открыть багажник, отдельных параметров в строках нет |
| `CloseTrunk` | BDC_Service | закрыть багажник, отдельных параметров в строках нет |
| `ControlPTSCmd` | BDC_Service | то же действие в TLV, `tBOXRemoteTrunk` 2 и 1, направление не подписано; на MQTT не слать |
| `ReserveOpenAir` | BDC_Service | `bookingACTactics` — JSON-строка с массивом из одного расписания; изменённое расписание отправляется отдельной командой; поля `orderStartTime` и `repetitionCycle` в GMT+8, `strategyID`, `opration` 2, `status` (`1` — добавление, `0` — удаление), `airTemperature` в десятых, `airRunTime`, `airMode`, `airOption`, `airWind`, `airPurifierOpenOrClose` |

Для `OpenAir` и `ReserveOpenAir` передаётся `выбранная температура × 10`; Hi представляется как 32,5 °C и передаётся как 325. Кодирование Hi требует проверки на автомобиле. Способ отправки Lo не подтверждён, поэтому он недоступен в командах.
| `ReserveCharge` | BDC_Service | заряд, окно времени, повтор, `taskId` |
| `CancelReserve` | BDC_Service | `function`, `taskId` |
| `SeatHeating` | BDC_Service | `SeatStatus` 1 подогрев, 2 вентиляция. `lfSeatStatus` и `rfSeatStatus`: 0 выкл, 1–3 ступень. Другой `SeatStatus` голова отвергает кодом 1000 |
| `SteeringWheelHeating` | BDC_Service | `steeringWheelHeating` |
| `ReservationBatteryHeating` | BDC_Service | конец по времени, повтор |
| `UnlockChargingGun` | BDC_Service | `lockOrUnlock` |
| `RemoteSavingMode` | BDC_Service | `openOrClose` |
| `SendDKeyBlack` | BDC_Service | `DKeyBlackInfo` |
| `ControlElectronicLock` | BDC_Service | без параметров |
| `AVPStart` | BDC_Service | `AVPOperate` |
| `RemoteUpdateCmd` | BDC_Service | две записи, mid 110 и 112, `openOrClose` |
| `setSentryMode` | BDC_Service | длительность, чувствительность, выключатель |
| `RearDefrostCtl` | BDC_Service | `openOrClose`, `runtime` |
| `RemoteWakeUp` | RemoteWakeUpService | отдельная ветка `handleMsg`, не обычный поиск по таблице |
| `DiagCommand` | BDC_Service | `diagonoticsData` |
| `CMD_3_10` | THU_Service | `funcType`, таймер живого AVM |

## Имена только в исполнителе

Строки в `trans.json` нет. `handleMsg` ищет `command_code` как раз по такой строке, поэтому имя может сработать, а состав `params` не известен.

`OpenTrunk`, `CloseTrunk`, `UnlockDoor`, `LockDoor`, `OpenSunRoofFun`, `CloseSunRoofFun`, `SkyWindowLiftUp`, `remoteACOpen`, `remoteACClose`, `OpenClosePurfier`, `CloseSteeringWheelHeat`, `ReservBatteryHeating`, `LocalOrderBatteryHeating`, `LocalOrderBatteryHeating_for216`, `ReservationBatteryHeating_for216`, `StopBatteryHeat`, `RemoteStartEngineDelegate`, `RemoteStopEngineDelegate`, `LowPowerStartEngineSet`, `Cnr_VideoMonitorSet`, `Cnr_VideoMonitorRecord`, `takePhoto`, `photograph`, `AppointmentCharging`, `AcChargeStartStopSet`, `LocalCancelReserve`.

`OpenClosePurfier` так и записано в бинарнике, с опечаткой. В таблице перевода имя другое: `OpenClosePurifier`.
