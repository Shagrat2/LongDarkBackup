package main

import "strings"

type Lang string

const (
	LangRU Lang = "ru"
	LangEN Lang = "en"
)

var currentLang = LangRU

func SetLang(l Lang) { currentLang = l }
func GetLang() Lang  { return currentLang }

// Message keys
const (
	MsgAppTitle            = "app_title"
	MsgNoSaves             = "no_saves"
	MsgBack                = "back"
	MsgSurvival            = "survival"
	MsgCondition           = "condition"
	MsgHunger              = "hunger"
	MsgThirst              = "thirst"
	MsgFatigue             = "fatigue"
	MsgFreezing            = "freezing"
	MsgWorldExplored       = "world_explored"
	MsgCharacter           = "character"
	MsgBackupLabel         = "backup_label"
	MsgSaveLabel           = "save_label"
	MsgRestore             = "restore"
	MsgRestoreConfirm      = "restore_confirm"
	MsgBackupFrom          = "backup_from"
	MsgOverwriteWarn       = "overwrite_warn"
	MsgEdit                = "edit"
	MsgEditTitle           = "edit_title"
	MsgConditionInput      = "condition_input"
	MsgCaloriesInput       = "calories_input"
	MsgThirstInput         = "thirst_input"
	MsgFatigueInput        = "fatigue_input"
	MsgFreezingInput       = "freezing_input"
	MsgNeedsSection        = "needs_section"
	MsgAfflSection         = "afflictions_section"
	MsgEditWarn            = "edit_warn"
	MsgRangeErr            = "range_error"
	MsgEditEmpty           = "edit_empty"
	MsgEditBadRequest      = "edit_bad_request"
	MsgEditApplyFailed     = "edit_apply_failed"
	MsgDelete              = "delete"
	MsgDeleteConfirm       = "delete_confirm"
	MsgDeleteDay           = "delete_day"
	MsgDeleteSave          = "delete_save"
	MsgDeleteFailed        = "delete_failed"
	MsgUnknownAffl         = "unknown_affliction"
	MsgUnknownItem         = "unknown_item"
	MsgInventorySec        = "inventory_section"
	MsgAddItem             = "add_item"
	MsgRemoveSelected      = "remove_selected"
	MsgRepair              = "repair"
	MsgDry                 = "dry"
	MsgUnits               = "units"
	MsgQuantity            = "quantity"
	MsgCopies              = "copies"
	MsgHot                 = "hot"
	MsgCooled              = "cooled"
	MsgWetness             = "wetness"
	MsgFrozen              = "frozen"
	MsgWellFed             = "well_fed"
	MsgWarming             = "warming"
	MsgCoffeeBuff          = "coffee_buff"
	MsgRestBuff            = "rest_buff"
	MsgWeather             = "weather"
	MsgWeatherClear        = "weather_clear"
	MsgWeatherPartlyCloudy = "weather_partly_cloudy"
	MsgWeatherCloudy       = "weather_cloudy"
	MsgWeatherLightFog     = "weather_light_fog"
	MsgWeatherLightSnow    = "weather_light_snow"
	MsgWeatherHeavySnow    = "weather_heavy_snow"
	MsgWeatherBlizzard     = "weather_blizzard"
	MsgWeatherClearAurora  = "weather_clear_aurora"
	MsgEffectsSection      = "effects_section"
	MsgUnitPieces          = "unit_pieces"
	MsgUnitLiters          = "unit_liters"
	MsgUnitCalories        = "unit_calories"
	MsgUnitKg              = "unit_kg"
	MsgUnitMixed           = "unit_mixed"
	MsgLiters              = "liters"
	MsgMl                  = "ml"
	MsgNotContainer        = "not_container"
	MsgHourRange           = "hour_range"
	MsgNoTimeData          = "no_time_data"
	MsgTabTime             = "tab_time"
	MsgTimeSection         = "time_section"
	MsgDayInput            = "day_input"
	MsgHourInput           = "hour_input"
	MsgHintDay             = "hint_day"
	MsgHintHour            = "hint_hour"
	MsgTimeWarn            = "time_warn"
	MsgDayLabel            = "day_label"
	MsgDayTooSmall         = "day_too_small"
	MsgFixVolume           = "fix_volume"
	MsgFixVolumePrompt     = "fix_volume_prompt"
	MsgUnitsInteger        = "units_integer"
	MsgInvTitle            = "inv_title"
	MsgAddItemSection      = "add_item_section"
	MsgPickItemHint        = "pick_item_hint"
	MsgAddToQueue          = "add_to_queue"
	MsgSearchItem          = "search_item"
	MsgItemsCount          = "items_count"
	MsgInventoryMissing    = "inventory_missing"
	MsgItemIndexErr        = "item_index_error"
	MsgSelectAll           = "select_all"
	MsgHintCondition       = "hint_condition"
	MsgHintCalories        = "hint_calories"
	MsgHintThirst          = "hint_thirst"
	MsgHintFatigue         = "hint_fatigue"
	MsgHintFreezing        = "hint_freezing"
	MsgConditionLeft       = "condition_left"
	MsgAffTimeLeft         = "aff_time_left"
	MsgAffTimeTotal        = "aff_time_total"
	MsgAffRestLeft         = "aff_rest_left"
	MsgAffRestTotal        = "aff_rest_total"
	MsgAffActive           = "aff_active"
	MsgAffElapsed          = "aff_elapsed"
	MsgTabParams           = "tab_params"
	MsgTabEffects          = "tab_effects"
	MsgTabAfflictions      = "tab_afflictions"
	MsgTabInventory        = "tab_inventory"
	MsgAllItems            = "all_items"
	MsgInInventory         = "in_inventory"
	MsgCatFood             = "cat_food"
	MsgCatFire             = "cat_fire"
	MsgCatWeapons          = "cat_weapons"
	MsgCatTools            = "cat_tools"
	MsgCatMedicine         = "cat_medicine"
	MsgCatMaterials        = "cat_materials"
	MsgCatClothing         = "cat_clothing"
	MsgCatKeys             = "cat_keys"
	MsgCatNotes            = "cat_notes"
	MsgCatMisc             = "cat_misc"
	MsgUnitHour            = "unit_hour"
	MsgUnitMin             = "unit_min"
	MsgSelectNone          = "select_none"
	MsgInventoryEmpty      = "inventory_empty"
	MsgRemoveConfirm       = "remove_confirm"
	MsgCancel              = "cancel"
	MsgFed                 = "fed"
	MsgStarvingHours       = "starving_hours"
	MsgBloodLoss           = "blood_loss"
	MsgBrokenRibs          = "broken_ribs"
	MsgBurns               = "burns"
	MsgElectricBurns       = "electric_burns"
	MsgFrostbite           = "frostbite"
	MsgSprainedAnkle       = "sprained_ankle"
	MsgSprainedWrist       = "sprained_wrist"
	MsgSprainPain          = "sprain_pain"
	MsgFoodPoisoning       = "food_poisoning"
	MsgDysentery           = "dysentery"
	MsgInfectionRisk       = "infection_risk"
	MsgInfection           = "infection"
	MsgHypothermia         = "hypothermia"
	MsgIntestinalPar       = "intestinal_parasites"
	MsgScurvy              = "scurvy"
	MsgHeadache            = "headache"
	MsgInsomnia            = "insomnia"
	MsgSevereLac           = "severe_laceration"
	MsgSuffocating         = "suffocating"
	MsgWeakConst           = "weak_constitution"
	MsgWeakJoints          = "weak_joints"
	MsgSourStomach         = "sour_stomach"
	MsgPoorCirc            = "poor_circulation"
	MsgUnsettledSleep      = "unsettled_sleep"
	MsgBrokenBody          = "broken_body"
	MsgSettings            = "settings"
	MsgBackupDir           = "backup_dir"
	MsgBackupDirHint       = "backup_dir_hint"
	MsgSave                = "save"
	MsgSettingsSaved       = "settings_saved"
	MsgPathRequired        = "path_required"
	MsgPathRelative        = "path_relative"
	MsgPathRoot            = "path_root"
	MsgDirCreateErr        = "dir_create_error"
	MsgDirNotWritable      = "dir_not_writable"
	MsgConfigReadErr       = "config_read_error"
	MsgConfigSaveErr       = "config_save_error"
)

var translations = map[Lang]map[string]string{
	LangRU: {
		MsgAppTitle:            "LONGDARK BACKUP",
		MsgNoSaves:             "Нет сохранений",
		MsgBack:                "НАЗАД",
		MsgSurvival:            "Выживание",
		MsgCondition:           "Состояние",
		MsgHunger:              "Голод",
		MsgThirst:              "Жажда",
		MsgFatigue:             "Усталость",
		MsgFreezing:            "Замерзание",
		MsgWorldExplored:       "Мир исследован",
		MsgCharacter:           "Персонаж",
		MsgBackupLabel:         "Бэкап",
		MsgSaveLabel:           "Сохранение",
		MsgRestore:             "ВОССТАНОВИТЬ",
		MsgRestoreConfirm:      "ВОССТАНОВИТЬ СОХРАНЕНИЕ?",
		MsgBackupFrom:          "Бэкап от",
		MsgOverwriteWarn:       "Текущее сохранение будет перезаписано.",
		MsgEdit:                "ИЗМЕНИТЬ",
		MsgEditTitle:           "РЕДАКТОР СОХРАНЕНИЯ",
		MsgConditionInput:      "Здоровье (100% — полное)",
		MsgCaloriesInput:       "Голод",
		MsgThirstInput:         "Жажда (100% — хочет пить)",
		MsgFatigueInput:        "Усталость (100% — вымотан)",
		MsgFreezingInput:       "Замерзание (100% — замёрз)",
		MsgNeedsSection:        "Основные параметры",
		MsgAfflSection:         "Болезни",
		MsgEditWarn:            "Перед сохранением будет создан бэкап текущих файлов сохранения. Закройте игру: если она запущена, она перезапишет изменения и правка не применится.",
		MsgRangeErr:            "Значение должно быть от %v до %v",
		MsgEditEmpty:           "Изменений нет",
		MsgEditBadRequest:      "Некорректный запрос",
		MsgEditApplyFailed:     "Не удалось применить изменения к сохранению",
		MsgDelete:              "Удалить",
		MsgDeleteConfirm:       "Удалить выбранные бэкапы? Действие необратимо.",
		MsgDeleteDay:           "Удалить день",
		MsgDeleteSave:          "Удалить сохранение",
		MsgDeleteFailed:        "Не удалось удалить бэкап",
		MsgUnknownAffl:         "Неизвестная болезнь: %s",
		MsgUnknownItem:         "Неизвестный предмет: %s",
		MsgInventorySec:        "Инвентарь",
		MsgAddItem:             "Добавить",
		MsgRemoveSelected:      "Удалить",
		MsgRepair:              "Починить",
		MsgDry:                 "Высушить",
		MsgUnits:               "Кол-во",
		MsgQuantity:            "Количество",
		MsgCopies:              "Копий",
		MsgHot:                 "горячий",
		MsgCooled:              "остыл",
		MsgWetness:             "Намокание",
		MsgFrozen:              "Заморозка",
		MsgWellFed:             "Бонус сытости (Well Fed)",
		MsgWarming:             "Согревание",
		MsgCoffeeBuff:          "Бодрость (кофе)",
		MsgRestBuff:            "Восстановление (отдых)",
		MsgWeather:             "Погода",
		MsgWeatherClear:        "Ясно",
		MsgWeatherPartlyCloudy: "Переменная облачность",
		MsgWeatherCloudy:       "Облачно",
		MsgWeatherLightFog:     "Легкий туман",
		MsgWeatherLightSnow:    "Небольшой снег",
		MsgWeatherHeavySnow:    "Сильный снег",
		MsgWeatherBlizzard:     "Метель",
		MsgWeatherClearAurora:  "Ясно, сияние",
		MsgEffectsSection:      "Эффекты",
		MsgUnitPieces:          "шт",
		MsgUnitLiters:          "л",
		MsgLiters:              "л",
		MsgMl:                  "мл",
		MsgNotContainer:        "Предмет №%s не является ёмкостью",
		MsgHourRange:           "Час должен быть от 0 до 23.99",
		MsgNoTimeData:          "В сохранении нет данных о времени",
		MsgTabTime:             "Время",
		MsgTimeSection:         "День и время суток",
		MsgDayInput:            "День в игре",
		MsgHourInput:           "Время суток, ч",
		MsgHintDay:             "Номер дня выживания",
		MsgHintHour:            "0 — полночь, 12 — полдень, 23 — вечер",
		MsgTimeWarn:            "День меняется вместе со счётчиками дней в сохранении. Солнце на карте, луна и история дневника остаются прежними.",
		MsgDayLabel:            "день %d",
		MsgDayTooSmall:         "Этот день меньше, чем позволяет прошедшее в игре время",
		MsgFixVolume:           "Исправить объём",
		MsgFixVolumePrompt:     "Объём в литрах (0–100):",
		MsgUnitCalories:        "ккал",
		MsgUnitKg:              "кг",
		MsgUnitMixed:           "см. ед.",
		MsgUnitsInteger:        "«%s» считается штуками — количество должно быть целым",
		MsgInvTitle:            "В инвентаре",
		MsgAddItemSection:      "Добавить предмет",
		MsgPickItemHint:        "Выберите предмет",
		MsgAddToQueue:          "Добавить",
		MsgSearchItem:          "Поиск",
		MsgItemsCount:          "предметов",
		MsgInventoryMissing:    "В сохранении нет инвентаря",
		MsgItemIndexErr:        "Нет предмета с номером %d",
		MsgSelectAll:           "Выбрать все",
		MsgHintCondition:       "0 — при смерти, 100 — полностью здоров",
		MsgHintCalories:        "Расходуется на выживание; 0 — голод",
		MsgHintThirst:          "Чем выше, тем сильнее хочет пить",
		MsgHintFatigue:         "Чем выше, тем сильнее усталость",
		MsgHintFreezing:        "Чем выше, тем сильнее замёрз",
		MsgConditionLeft:       "Осталось",
		MsgAffTimeLeft:         "осталось",
		MsgAffTimeTotal:        "всего",
		MsgAffRestLeft:         "отдых",
		MsgAffRestTotal:        "нужно",
		MsgAffActive:           "активно",
		MsgAffElapsed:          "длится",
		MsgTabParams:           "Параметры",
		MsgTabEffects:          "Эффекты",
		MsgTabAfflictions:      "Болезни",
		MsgTabInventory:        "Инвентарь",
		MsgAllItems:            "Все",
		MsgInInventory:         "В инвентаре",
		MsgCatFood:             "Еда",
		MsgCatFire:             "Огонь",
		MsgCatWeapons:          "Оружие",
		MsgCatTools:            "Инструменты",
		MsgCatMedicine:         "Медицина",
		MsgCatMaterials:        "Материалы",
		MsgCatClothing:         "Одежда",
		MsgCatKeys:             "Ключи",
		MsgCatNotes:            "Записки",
		MsgCatMisc:             "Прочее",
		MsgUnitHour:            "ч",
		MsgUnitMin:             "мин",
		MsgSelectNone:          "Снять выбор",
		MsgInventoryEmpty:      "Инвентарь пуст",
		MsgRemoveConfirm:       "Удалить выбранные предметы?",
		MsgCancel:              "ОТМЕНА",
		MsgFed:                 "Сыт",
		MsgStarvingHours:       "ч голодания",
		MsgBloodLoss:           "Кровотечение",
		MsgBrokenRibs:          "Сломанные рёбра",
		MsgBurns:               "Ожог",
		MsgElectricBurns:       "Электрический ожог",
		MsgFrostbite:           "Обморожение",
		MsgSprainedAnkle:       "Растяжение ноги",
		MsgSprainedWrist:       "Растяжение руки",
		MsgSprainPain:          "Боль от растяжения",
		MsgFoodPoisoning:       "Пищевое отравление",
		MsgDysentery:           "Дизентерия",
		MsgInfectionRisk:       "Риск инфекции",
		MsgInfection:           "Инфекция",
		MsgHypothermia:         "Гипотермия",
		MsgIntestinalPar:       "Кишечные паразиты",
		MsgScurvy:              "Цинга",
		MsgHeadache:            "Головная боль",
		MsgInsomnia:            "Бессонница",
		MsgSevereLac:           "Рваная рана",
		MsgSuffocating:         "Удушье",
		MsgWeakConst:           "Слабое телосложение",
		MsgWeakJoints:          "Слабые суставы",
		MsgSourStomach:         "Слабый желудок",
		MsgPoorCirc:            "Плохое кровообращение",
		MsgUnsettledSleep:      "Беспокойный сон",
		MsgBrokenBody:          "Измождённое тело",
		MsgSettings:            "НАСТРОЙКИ",
		MsgBackupDir:           "Папка для бэкапов",
		MsgBackupDirHint:       "Абсолютный путь к папке, где хранятся резервные копии. Например: /Volumes/Disk/LongDarkBackup",
		MsgSave:                "СОХРАНИТЬ",
		MsgSettingsSaved:       "Настройки сохранены",
		MsgPathRequired:        "Укажите путь к папке",
		MsgPathRelative:        "Путь должен быть абсолютным",
		MsgPathRoot:            "Нельзя использовать корень диска",
		MsgDirCreateErr:        "Не удалось создать папку",
		MsgDirNotWritable:      "Нет прав на запись в папку",
		MsgConfigReadErr:       "Не удалось прочитать конфигурацию",
		MsgConfigSaveErr:       "Не удалось сохранить настройки",
	},
	LangEN: {
		MsgAppTitle:            "LONGDARK BACKUP",
		MsgNoSaves:             "No saves found",
		MsgBack:                "BACK",
		MsgSurvival:            "Survival",
		MsgCondition:           "Condition",
		MsgHunger:              "Hunger",
		MsgThirst:              "Thirst",
		MsgFatigue:             "Fatigue",
		MsgFreezing:            "Freezing",
		MsgWorldExplored:       "World explored",
		MsgCharacter:           "Character",
		MsgBackupLabel:         "Backup",
		MsgSaveLabel:           "Save",
		MsgRestore:             "RESTORE",
		MsgRestoreConfirm:      "RESTORE SAVE?",
		MsgBackupFrom:          "Backup from",
		MsgOverwriteWarn:       "Current save will be overwritten.",
		MsgEdit:                "EDIT",
		MsgEditTitle:           "SAVE EDITOR",
		MsgConditionInput:      "Health (100% = full)",
		MsgCaloriesInput:       "Hunger",
		MsgThirstInput:         "Thirst (100% = thirsty)",
		MsgFatigueInput:        "Fatigue (100% = exhausted)",
		MsgFreezingInput:       "Freezing (100% = frozen)",
		MsgNeedsSection:        "Main parameters",
		MsgAfflSection:         "Afflictions",
		MsgEditWarn:            "A backup of the current save files will be created before saving. Close the game first: if it is running it will overwrite the changes and the edit will not apply.",
		MsgRangeErr:            "Value must be between %v and %v",
		MsgEditEmpty:           "Nothing to change",
		MsgEditBadRequest:      "Invalid request",
		MsgEditApplyFailed:     "Failed to apply changes to the save",
		MsgDelete:              "Delete",
		MsgDeleteConfirm:       "Delete the selected backups? This cannot be undone.",
		MsgDeleteDay:           "Delete day",
		MsgDeleteSave:          "Delete save",
		MsgDeleteFailed:        "Failed to delete backup",
		MsgUnknownAffl:         "Unknown affliction: %s",
		MsgUnknownItem:         "Unknown item: %s",
		MsgInventorySec:        "Inventory",
		MsgAddItem:             "Add",
		MsgRemoveSelected:      "Remove",
		MsgRepair:              "Repair",
		MsgDry:                 "Dry",
		MsgUnits:               "Count",
		MsgQuantity:            "Quantity",
		MsgCopies:              "Copies",
		MsgHot:                 "hot",
		MsgCooled:              "cooled",
		MsgWetness:             "Wetness",
		MsgFrozen:              "Frozen",
		MsgWellFed:             "Well Fed bonus",
		MsgWarming:             "Warming",
		MsgCoffeeBuff:          "Coffee fatigue",
		MsgRestBuff:            "Rest recovery",
		MsgWeather:             "Weather",
		MsgWeatherClear:        "Clear",
		MsgWeatherPartlyCloudy: "Partly cloudy",
		MsgWeatherCloudy:       "Cloudy",
		MsgWeatherLightFog:     "Light fog",
		MsgWeatherLightSnow:    "Light snow",
		MsgWeatherHeavySnow:    "Heavy snow",
		MsgWeatherBlizzard:     "Blizzard",
		MsgWeatherClearAurora:  "Clear aurora",
		MsgEffectsSection:      "Effects",
		MsgUnitPieces:          "pcs",
		MsgUnitLiters:          "L",
		MsgLiters:              "L",
		MsgMl:                  "ml",
		MsgNotContainer:        "Item #%s is not a container",
		MsgHourRange:           "Hour must be between 0 and 23.99",
		MsgNoTimeData:          "Save has no time data",
		MsgTabTime:             "Time",
		MsgTimeSection:         "Day and time of day",
		MsgDayInput:            "In-game day",
		MsgHourInput:           "Time of day, h",
		MsgHintDay:             "Survival day number",
		MsgHintHour:            "0 = midnight, 12 = noon, 23 = evening",
		MsgTimeWarn:            "The day updates the day counters in the save. The map sun, moon and journal history stay as they were.",
		MsgDayLabel:            "day %d",
		MsgDayTooSmall:         "That day is earlier than the in-game hours allow",
		MsgFixVolume:           "Fix volume",
		MsgFixVolumePrompt:     "Volume in liters (0–100):",
		MsgUnitCalories:        "kcal",
		MsgUnitKg:              "kg",
		MsgUnitMixed:           "mixed",
		MsgUnitsInteger:        "%s is counted in pieces — use a whole number",
		MsgInvTitle:            "In inventory",
		MsgAddItemSection:      "Add item",
		MsgPickItemHint:        "Pick an item",
		MsgAddToQueue:          "Add",
		MsgSearchItem:          "Search",
		MsgItemsCount:          "items",
		MsgInventoryMissing:    "Save has no inventory",
		MsgItemIndexErr:        "No item with index %d",
		MsgSelectAll:           "Select all",
		MsgHintCondition:       "0 = dying, 100 = fully healthy",
		MsgHintCalories:        "Burned to survive; 0 = starving",
		MsgHintThirst:          "Higher = more thirsty",
		MsgHintFatigue:         "Higher = more tired",
		MsgHintFreezing:        "Higher = more frozen",
		MsgConditionLeft:       "Left",
		MsgAffTimeLeft:         "left",
		MsgAffTimeTotal:        "total",
		MsgAffRestLeft:         "rest",
		MsgAffRestTotal:        "needed",
		MsgAffActive:           "active",
		MsgAffElapsed:          "lasting",
		MsgTabParams:           "Parameters",
		MsgTabEffects:          "Effects",
		MsgTabAfflictions:      "Afflictions",
		MsgTabInventory:        "Inventory",
		MsgAllItems:            "All",
		MsgInInventory:         "In inventory",
		MsgCatFood:             "Food",
		MsgCatFire:             "Fire",
		MsgCatWeapons:          "Weapons",
		MsgCatTools:            "Tools",
		MsgCatMedicine:         "Medicine",
		MsgCatMaterials:        "Materials",
		MsgCatClothing:         "Clothing",
		MsgCatKeys:             "Keys",
		MsgCatNotes:            "Notes",
		MsgCatMisc:             "Other",
		MsgUnitHour:            "h",
		MsgUnitMin:             "min",
		MsgSelectNone:          "Select none",
		MsgInventoryEmpty:      "Inventory is empty",
		MsgRemoveConfirm:       "Remove selected items?",
		MsgCancel:              "CANCEL",
		MsgFed:                 "Fed",
		MsgStarvingHours:       "h starving",
		MsgBloodLoss:           "Blood loss",
		MsgBrokenRibs:          "Broken ribs",
		MsgBurns:               "Burns",
		MsgElectricBurns:       "Electric burns",
		MsgFrostbite:           "Frostbite",
		MsgSprainedAnkle:       "Sprained ankle",
		MsgSprainedWrist:       "Sprained wrist",
		MsgSprainPain:          "Sprain pain",
		MsgFoodPoisoning:       "Food poisoning",
		MsgDysentery:           "Dysentery",
		MsgInfectionRisk:       "Infection risk",
		MsgInfection:           "Infection",
		MsgHypothermia:         "Hypothermia",
		MsgIntestinalPar:       "Intestinal parasites",
		MsgScurvy:              "Scurvy",
		MsgHeadache:            "Headache",
		MsgInsomnia:            "Insomnia",
		MsgSevereLac:           "Severe laceration",
		MsgSuffocating:         "Suffocating",
		MsgWeakConst:           "Weak constitution",
		MsgWeakJoints:          "Weak joints",
		MsgSourStomach:         "Sour stomach",
		MsgPoorCirc:            "Poor circulation",
		MsgUnsettledSleep:      "Unsettled sleep",
		MsgBrokenBody:          "Broken body",
		MsgSettings:            "SETTINGS",
		MsgBackupDir:           "Backup folder",
		MsgBackupDirHint:       "Absolute path to the folder where backups are stored. For example: /Volumes/Disk/LongDarkBackup",
		MsgSave:                "SAVE",
		MsgSettingsSaved:       "Settings saved",
		MsgPathRequired:        "Folder path is required",
		MsgPathRelative:        "Path must be absolute",
		MsgPathRoot:            "Disk root cannot be used",
		MsgDirCreateErr:        "Cannot create folder",
		MsgDirNotWritable:      "Folder is not writable",
		MsgConfigReadErr:       "Cannot read settings",
		MsgConfigSaveErr:       "Cannot save settings",
	},
}

func T(key string) string {
	if m, ok := translations[currentLang]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	if m, ok := translations[LangEN]; ok {
		if s, ok := m[key]; ok {
			return s
		}
	}
	return key
}

func DetectLang(cookie, acceptLang string) Lang {
	if cookie == "en" {
		return LangEN
	}
	if cookie == "ru" {
		return LangRU
	}
	if strings.Contains(acceptLang, "ru") {
		return LangRU
	}
	return LangEN
}
