package main

import (
	"fmt"
	"html/template"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
)

// Входные данные одного маркетплейса
type MarketplaceInput struct {
	Name       string
	Revenue    float64
	Orders     int
	Views      int
	NewClients int
	AdCost     float64
	Commission float64
	Logistics  float64
	ReturnCost float64
	Packaging  float64
}

// Рассчитанные KPI
type KPIs struct {
	ROI        float64
	CPA        float64
	Conversion float64
	AvgCheck   float64
	ReturnRate float64
	TotalCosts float64
}

// Результат для одного маркетплейса (вход + KPI)
type MarketplaceResult struct {
	Input MarketplaceInput
	KPIs  KPIs
}

// Целевые пороги (настройки пользователя)
type TargetValues struct {
	TargetROI          float64 // желаемый ROI в процентах
	TargetConversion   float64 // желаемая конверсия в процентах
	MaxReturnRate      float64 // максимально допустимый возврат в процентах
	MaxCommissionShare float64 // максимально допустимая доля комиссии в выручке (%)
	MaxLogisticsShare  float64 // максимально допустимая доля (логистика+возвраты)/выручка (%)
	MaxCPA             float64 // максимально допустимая стоимость привлечения (руб)
}

// Данные для шаблона
type PageData struct {
	ShowResults        bool
	Results            []MarketplaceResult
	RecommendationsPos []RecommendationItem // для положительной таблицы
	RecommendationsNeg []RecommendationItem // для отрицательной таблицы
	Targets            TargetValues
	Marketplaces       []MarketplaceInput // для начальной формы
}

type RecommendationItem struct {
	Factor         string
	Metrics        string // краткое описание показателей
	Recommendation string
}

// Вычисление KPI
func calculateKPI(data MarketplaceInput) KPIs {
	totalCosts := data.AdCost + data.Commission + data.Logistics + data.ReturnCost + data.Packaging
	roi := 0.0
	if totalCosts > 0 {
		roi = ((data.Revenue - totalCosts) / totalCosts) * 100
	}
	cpa := 0.0
	if data.NewClients > 0 {
		cpa = totalCosts / float64(data.NewClients)
	}
	conversion := 0.0
	if data.Views > 0 {
		conversion = (float64(data.Orders) / float64(data.Views)) * 100
	}
	avgCheck := 0.0
	if data.Orders > 0 {
		avgCheck = data.Revenue / float64(data.Orders)
	}
	returnRate := 0.0
	if data.Revenue > 0 {
		returnRate = (data.ReturnCost / data.Revenue) * 100
	}
	return KPIs{
		ROI:        round(roi, 2),
		CPA:        round(cpa, 2),
		Conversion: round(conversion, 2),
		AvgCheck:   round(avgCheck, 2),
		ReturnRate: round(returnRate, 2),
		TotalCosts: round(totalCosts, 2),
	}
}

func round(val float64, precision int) float64 {
	ratio := 1.0
	for i := 0; i < precision; i++ {
		ratio *= 10
	}
	return float64(int(val*ratio+0.5)) / ratio
}

// Генерация рекомендаций на основе результатов и целевых значений
func generateRecommendations(results []MarketplaceResult, targets TargetValues) (posRecs, negRecs []RecommendationItem) {
	if len(results) == 0 {
		return
	}

	// --- ПОЛОЖИТЕЛЬНЫЕ ФАКТОРЫ ---

	// 1. Снижение издержек
	bestROI := results[0]
	for _, r := range results {
		if r.KPIs.ROI > bestROI.KPIs.ROI {
			bestROI = r
		}
	}
	metricsROI := ""
	for _, r := range results {
		metricsROI += r.Input.Name + " ROI " + formatFloat(r.KPIs.ROI) + "%, "
	}
	recROI := ""
	if bestROI.KPIs.ROI > targets.TargetROI {
		recROI = "Перераспределить рекламный бюджет в пользу канала-лидера (" + bestROI.Input.Name + ")."
	} else {
		recROI = "Пересмотреть ассортимент или цены – ROI всех каналов ниже целевого."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Снижение издержек",
		Metrics:        metricsROI,
		Recommendation: recROI,
	})

	// 2. Круглосуточная доступность
	bestRevenue := results[0]
	totalRevenue := 0.0
	for _, r := range results {
		totalRevenue += r.Input.Revenue
		if r.Input.Revenue > bestRevenue.Input.Revenue {
			bestRevenue = r
		}
	}
	metricsRev := ""
	for _, r := range results {
		metricsRev += r.Input.Name + " выручка " + formatMoney(r.Input.Revenue) + ", "
	}
	recRev := ""
	if bestRevenue.Input.Revenue/totalRevenue*100 > 60 {
		recRev = "Сконцентрировать рекламный бюджет на канале с максимальным доходом (" + bestRevenue.Input.Name + ")."
	} else {
		recRev = "Распределить бюджет равномерно, так как ни один канал не доминирует."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Круглосуточная доступность к широкой аудитории",
		Metrics:        metricsRev,
		Recommendation: recRev,
	})

	// 3. Расширенные возможности маркетинга
	bestConv := results[0]
	for _, r := range results {
		if r.KPIs.Conversion > bestConv.KPIs.Conversion {
			bestConv = r
		}
	}
	metricsConv := ""
	for _, r := range results {
		metricsConv += r.Input.Name + " конверсия " + formatFloat(r.KPIs.Conversion) + "%, "
	}
	recConv := ""
	if bestConv.KPIs.Conversion > targets.TargetConversion {
		recConv = "Использовать оформление карточек и рекламные приёмы канала-лидера (" + bestConv.Input.Name + ") на остальных площадках."
	} else {
		recConv = "Конверсия всех каналов ниже целевой. Улучшить карточки товаров (фото, видео, описания)."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Расширенные возможности маркетинга и упрощение документооборота",
		Metrics:        metricsConv,
		Recommendation: recConv,
	})

	// 4. Улучшенный сервис и доверие
	avgCheckAll := 0.0
	maxReturn := 0.0
	for _, r := range results {
		avgCheckAll += r.KPIs.AvgCheck
		if r.KPIs.ReturnRate > maxReturn {
			maxReturn = r.KPIs.ReturnRate
		}
	}
	avgCheckAll /= float64(len(results))
	metricsService := "Средний чек " + formatMoney(avgCheckAll) + ", возвраты " + formatFloat(maxReturn) + "%"
	recService := ""
	if avgCheckAll > 5000 && maxReturn < targets.MaxReturnRate {
		recService = "Внедрить программу лояльности, можно повысить цены на 5–7%."
	} else if avgCheckAll <= 5000 {
		recService = "Средний чек низкий. Предлагать комплекты, скидки за сумму заказа."
	} else if maxReturn >= targets.MaxReturnRate {
		recService = "Высокий процент возвратов. Улучшить упаковку, проверить соответствие товара описанию."
	} else {
		recService = "Поддерживать текущий уровень сервиса."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Улучшенный сервис для клиентов и формирование доверия",
		Metrics:        metricsService,
		Recommendation: recService,
	})

	// 5. Широкий доступ возможностей
	bestShare := results[0]
	for _, r := range results {
		if r.Input.Revenue/totalRevenue > bestShare.Input.Revenue/totalRevenue {
			bestShare = r
		}
	}
	share := bestShare.Input.Revenue / totalRevenue * 100
	metricsShare := "Доля " + bestShare.Input.Name + " в выручке " + formatFloat(share) + "%"
	recShare := ""
	if share > 60 {
		recShare = "Расширить ассортимент на этом канале (" + bestShare.Input.Name + ")."
	} else if share < 30 {
		recShare = "Оценить целесообразность присутствия, возможно, перенаправить бюджет."
	} else {
		recShare = "Доля канала в пределах нормы, поддерживать текущую стратегию."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Широкий доступ возможностей",
		Metrics:        metricsShare,
		Recommendation: recShare,
	})

	// 6. Ускорение роста (динамика – для простоты сравниваем с предыдущим периодом, но т.к. данных нет, дадим общую рекомендацию)
	metricsGrowth := "За отчётный период продажи составили " + formatMoney(totalRevenue)
	recGrowth := "Увеличить инвестиции в продвижение на 20–30% при положительной динамике, иначе пересмотреть стратегию."
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Ускорение роста и масштабирования",
		Metrics:        metricsGrowth,
		Recommendation: recGrowth,
	})

	// 7. Упрощение бизнес-процессов
	totalCostsSum := 0.0
	for _, r := range results {
		totalCostsSum += r.KPIs.TotalCosts
	}
	metricsCosts := "Общие затраты " + formatMoney(totalCostsSum)
	recCosts := "Передать логистику маркетплейсу (модель полного фулфилмента, если доступна) для снижения нагрузки."
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Упрощение бизнес-процессов",
		Metrics:        metricsCosts,
		Recommendation: recCosts,
	})

	// 8. Формирование имиджа
	metricsImage := "Средний чек " + formatMoney(avgCheckAll) + ", возвраты " + formatFloat(maxReturn) + "%"
	recImage := ""
	if avgCheckAll > 5000 && maxReturn < targets.MaxReturnRate {
		recImage = "Активно работать с отзывами, добавлять сертификаты, гарантии."
	} else {
		recImage = "Добавить видеообзоры, отзывы клиентов, гарантийные обязательства."
	}
	posRecs = append(posRecs, RecommendationItem{
		Factor:         "Формирование имиджа",
		Metrics:        metricsImage,
		Recommendation: recImage,
	})

	// --- ОТРИЦАТЕЛЬНЫЕ ФАКТОРЫ ---

	// 1. Зависимость от платформы (комиссия+штрафы)
	for _, r := range results {
		commissionShare := (r.Input.Commission / r.Input.Revenue) * 100
		metricsComm := r.Input.Name + " комиссия " + formatFloat(commissionShare) + "% от выручки"
		recComm := ""
		if commissionShare > targets.MaxCommissionShare {
			recComm = "Развивать собственный сайт или прямые продажи, снижать долю маркетплейса."
		} else {
			recComm = "Зависимость низкая, можно расширять присутствие."
		}
		negRecs = append(negRecs, RecommendationItem{
			Factor:         "Зависимость от платформы (" + r.Input.Name + ")",
			Metrics:        metricsComm,
			Recommendation: recComm,
		})
	}

	// 2. Доставка и возвраты
	for _, r := range results {
		logReturnShare := (r.Input.Logistics + r.Input.ReturnCost) / r.Input.Revenue * 100
		metricsLog := r.Input.Name + " (логистика+возвраты) " + formatFloat(logReturnShare) + "% от выручки"
		recLog := ""
		if logReturnShare > targets.MaxLogisticsShare {
			recLog = "Оптимизировать упаковку, использовать склады маркетплейса для ускорения доставки."
		} else {
			recLog = "Логистика эффективна, поддерживать стандарты."
		}
		negRecs = append(negRecs, RecommendationItem{
			Factor:         "Доставка и возврат товаров (" + r.Input.Name + ")",
			Metrics:        metricsLog,
			Recommendation: recLog,
		})
	}

	// 3. Конкуренция и цены
	for _, r := range results {
		metricsComp := r.Input.Name + " конверсия " + formatFloat(r.KPIs.Conversion) + "%, CPA " + formatMoney(r.KPIs.CPA)
		recComp := ""
		if r.KPIs.Conversion < targets.TargetConversion || r.KPIs.CPA > targets.MaxCPA {
			recComp = "Улучшить SEO карточек, добавить уникальные фото/видео, выделить преимущества."
		} else {
			recComp = "Позиции хорошие, можно тестировать повышение цен."
		}
		negRecs = append(negRecs, RecommendationItem{
			Factor:         "Конкуренция и цены (" + r.Input.Name + ")",
			Metrics:        metricsComp,
			Recommendation: recComp,
		})
	}

	// 4. Комиссии и штрафы
	for _, r := range results {
		commissionShare := (r.Input.Commission / r.Input.Revenue) * 100
		metricsCommOnly := r.Input.Name + " доля комиссии " + formatFloat(commissionShare) + "%"
		recCommOnly := ""
		if commissionShare > targets.MaxCommissionShare {
			recCommOnly = "Перейти на модель с меньшей комиссией (например, FBS/realFBS, DBS)."
		} else {
			recCommOnly = "Модель оптимальна."
		}
		negRecs = append(negRecs, RecommendationItem{
			Factor:         "Комиссии и штрафы (" + r.Input.Name + ")",
			Metrics:        metricsCommOnly,
			Recommendation: recCommOnly,
		})
	}

	// 5. Невыгодные условия для уникальных товаров (общая рекомендация)
	metricsUnique := "Конверсия в среднем " + formatFloat((results[0].KPIs.Conversion+results[1].KPIs.Conversion)/2) + "%"
	recUnique := "Создать отдельную витрину под заказ, использовать инструмент «запрос цены» или консультацию перед покупкой."
	negRecs = append(negRecs, RecommendationItem{
		Factor:         "Невыгодные условия для уникальных товаров",
		Metrics:        metricsUnique,
		Recommendation: recUnique,
	})

	// 6. Безопасность информации
	negRecs = append(negRecs, RecommendationItem{
		Factor:         "Безопасность и охрана информации",
		Metrics:        "Потенциальный риск утечки данных",
		Recommendation: "Заключить официальные договоры, использовать лицензионное ПО для ЭДО, шифрование данных.",
	})

	// 7. Техническая стабильность
	negRecs = append(negRecs, RecommendationItem{
		Factor:         "Зависимость от технической стабильности",
		Metrics:        "Сбоев не зафиксировано",
		Recommendation: "Резервное копирование карточек, duplicрование контента на двух площадках, мониторинг.",
	})

	return
}

func formatMoney(v float64) string {
	return strconv.FormatFloat(v, 'f', 0, 64) + " руб."
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func parseFloat(s string) float64 {
	if s == "" {
		return 0
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func parseInt(s string) int {
	if s == "" {
		return 0
	}
	v, _ := strconv.Atoi(s)
	return v
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		err := r.ParseForm()
		if err != nil {
			http.Error(w, "Ошибка чтения формы", http.StatusBadRequest)
			return
		}
		count, _ := strconv.Atoi(r.FormValue("marketplace_count"))
		if count == 0 {
			count = 1
		}
		results := make([]MarketplaceResult, 0, count)
		for i := 0; i < count; i++ {
			prefix := "mp_" + strconv.Itoa(i) + "_"
			input := MarketplaceInput{
				Name:       r.FormValue(prefix + "name"),
				Revenue:    parseFloat(r.FormValue(prefix + "revenue")),
				Orders:     parseInt(r.FormValue(prefix + "orders")),
				Views:      parseInt(r.FormValue(prefix + "views")),
				NewClients: parseInt(r.FormValue(prefix + "new_clients")),
				AdCost:     parseFloat(r.FormValue(prefix + "ad_cost")),
				Commission: parseFloat(r.FormValue(prefix + "commission")),
				Logistics:  parseFloat(r.FormValue(prefix + "logistics")),
				ReturnCost: parseFloat(r.FormValue(prefix + "returns")),
				Packaging:  parseFloat(r.FormValue(prefix + "packaging")),
			}
			kpis := calculateKPI(input)
			results = append(results, MarketplaceResult{Input: input, KPIs: kpis})
		}
		// Целевые значения из формы
		targets := TargetValues{
			TargetROI:          parseFloat(r.FormValue("target_roi")),
			TargetConversion:   parseFloat(r.FormValue("target_conversion")),
			MaxReturnRate:      parseFloat(r.FormValue("max_return_rate")),
			MaxCommissionShare: parseFloat(r.FormValue("max_commission_share")),
			MaxLogisticsShare:  parseFloat(r.FormValue("max_logistics_share")),
			MaxCPA:             parseFloat(r.FormValue("max_cpa")),
		}
		// Если целевые не заданы, ставим разумные значения по умолчанию
		if targets.TargetROI == 0 {
			targets.TargetROI = 200
		}
		if targets.TargetConversion == 0 {
			targets.TargetConversion = 1.0
		}
		if targets.MaxReturnRate == 0 {
			targets.MaxReturnRate = 5.0
		}
		if targets.MaxCommissionShare == 0 {
			targets.MaxCommissionShare = 10.0
		}
		if targets.MaxLogisticsShare == 0 {
			targets.MaxLogisticsShare = 5.0
		}
		if targets.MaxCPA == 0 {
			targets.MaxCPA = 3000
		}

		posRecs, negRecs := generateRecommendations(results, targets)

		data := PageData{
			ShowResults:        true,
			Results:            results,
			RecommendationsPos: posRecs,
			RecommendationsNeg: negRecs,
			Targets:            targets,
		}
		tmpl := template.Must(template.ParseFiles("templates/index.html"))
		tmpl.Execute(w, data)
		return
	}

	// GET: показываем форму с одним пустым маркетплейсом и настройками по умолчанию
	defaultTargets := TargetValues{
		TargetROI:          200,
		TargetConversion:   1.0,
		MaxReturnRate:      5.0,
		MaxCommissionShare: 10.0,
		MaxLogisticsShare:  5.0,
		MaxCPA:             3000,
	}
	data := PageData{
		ShowResults:  false,
		Marketplaces: []MarketplaceInput{{Name: ""}},
		Targets:      defaultTargets,
	}

	tmpl := template.Must(template.New("index.html").ParseFiles("templates/index.html"))
	tmpl.Execute(w, data)
}

func main() {
	go func() {
		fmt.Println("Application start")
		if err := http.ListenAndServe(":8080", nil); err != nil {
			fmt.Printf("HTTP server error: %v\n", err)
		}
	}()

	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM)

	<-signalChan

	fmt.Println("Received termination signal, shutting down...")
}
