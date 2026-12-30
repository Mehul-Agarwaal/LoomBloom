package store

import (
	"context"
	"sync"
)

type Dashboard struct {
	Organization      Organization
	MachineCount      int
	WorkerCount       int
	StockQuantity     float64
	RawMaterialCount  int
	SparePartCount    int
	PaymentTotal      float64
	TodayProduction   float64
	RecentMachines    []Machine
	RecentWorkers     []Worker
	RecentStockItems  []StockItem
	RecentProductions []ProductionEntry
}

func (s Store) Dashboard(ctx context.Context, org Organization) (Dashboard, error) {
	var dashboard Dashboard
	dashboard.Organization = org
	organizationID := org.ID

	const summaryQuery = `
		SELECT
			(SELECT COUNT(*) FROM machines WHERE organization_id = $1),
			(SELECT COUNT(*) FROM workers WHERE organization_id = $1),
			(SELECT COALESCE(SUM(quantity), 0) FROM stock_items WHERE organization_id = $1),
			(SELECT COUNT(*) FROM raw_materials WHERE organization_id = $1),
			(SELECT COUNT(*) FROM spare_parts WHERE organization_id = $1),
			(SELECT COALESCE(SUM(amount), 0) FROM payments WHERE organization_id = $1),
			(SELECT COALESCE(SUM(quantity), 0) FROM production_entries WHERE organization_id = $1 AND entry_date = CURRENT_DATE)
	`
	if err := s.db.QueryRowContext(ctx, summaryQuery, organizationID).Scan(
		&dashboard.MachineCount,
		&dashboard.WorkerCount,
		&dashboard.StockQuantity,
		&dashboard.RawMaterialCount,
		&dashboard.SparePartCount,
		&dashboard.PaymentTotal,
		&dashboard.TodayProduction,
	); err != nil {
		return dashboard, err
	}

	var (
		wg          sync.WaitGroup
		machines    []Machine
		workers     []Worker
		stockItems  []StockItem
		productions []ProductionEntry
		errMachines error
		errWorkers  error
		errStock    error
		errProd     error
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		machines, errMachines = s.ListMachines(ctx, organizationID)
	}()
	go func() {
		defer wg.Done()
		workers, errWorkers = s.ListWorkers(ctx, organizationID)
	}()
	go func() {
		defer wg.Done()
		stockItems, errStock = s.ListStockItems(ctx, organizationID)
	}()
	go func() {
		defer wg.Done()
		productions, errProd = s.ListProductionEntries(ctx, organizationID)
	}()
	wg.Wait()

	for _, err := range []error{errMachines, errWorkers, errStock, errProd} {
		if err != nil {
			return dashboard, err
		}
	}

	dashboard.RecentMachines = limitMachines(machines, 4)
	dashboard.RecentWorkers = limitWorkers(workers, 4)
	dashboard.RecentStockItems = limitStockItems(stockItems, 4)
	dashboard.RecentProductions = limitProductionEntries(productions, 5)

	return dashboard, nil
}

func limitMachines(items []Machine, limit int) []Machine {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}

func limitWorkers(items []Worker, limit int) []Worker {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}

func limitStockItems(items []StockItem, limit int) []StockItem {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}

func limitProductionEntries(items []ProductionEntry, limit int) []ProductionEntry {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}
