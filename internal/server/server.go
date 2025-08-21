package server

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v2"

	"ect_inventory/internal/auth"
	"ect_inventory/internal/models"
	"ect_inventory/internal/sheets"
)

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func New() *fiber.App {
	app := fiber.New()
	app.Use(auth.WithCORS())

	app.Get("/api/health", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true}) })

	app.Get("/api/equipment", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
		items, err := readInventory(ctx, cli, keyword)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		return c.JSON(items)
	})

	app.Get("/api/equipment/availability", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		dateISO := c.Query("dateISO")
		keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
		items, err := readInventory(ctx, cli, keyword)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		if dateISO != "" {
			alloc, _ := mapAllocationsByName(ctx, cli, dateISO)
			for i := range items {
				ready := 0
				for _, u := range items[i].Units {
					if u.Status == models.StatusReady {
						ready++
					}
				}
				used := alloc[strings.ToLower(items[i].Name)]
				balance := ready - used
				if balance < 0 {
					balance = 0
				}
				if balance < ready {
					newUnits := make([]models.EquipmentUnit, 0, len(items[i].Units))
					count := 0
					for _, u := range items[i].Units {
						if u.Status == models.StatusReady && count < balance {
							newUnits = append(newUnits, u)
							count++
							continue
						}
						if u.Status != models.StatusReady {
							newUnits = append(newUnits, u)
						}
					}
					items[i].Units = newUnits
				}
			}
		}
		return c.JSON(items)
	})

	app.Get("/api/equipment/:id", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		id := c.Params("id")
		items, err := readInventory(ctx, cli, "")
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		for _, it := range items {
			if it.ID == id {
				return c.JSON(it)
			}
		}
		return c.Status(404).SendString("not found")
	})

	app.Get("/api/debug/inventory-headers", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		rows, err := cli.ReadAll(ctx, cli.InventoryID, cli.InventoryName)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		if len(rows) == 0 {
			return c.JSON(fiber.Map{"rows": 0})
		}
		return c.JSON(fiber.Map{
			"sheetName": cli.InventoryName,
			"rows":      len(rows),
			"headerRaw": rows[0],
		})
	})

	app.Get("/api/debug/requests-headers", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		if len(rows) == 0 {
			return c.JSON(fiber.Map{"rows": 0})
		}
		return c.JSON(fiber.Map{"sheetName": cli.RequestsName, "rows": len(rows), "headerRaw": rows[0]})
	})

	app.Get("/api/requests", func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		date := c.Query("date")
		out, err := readRequests(ctx, cli, date)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		return c.JSON(out)
	})

	app.Post("/api/requests/:row/approve", auth.RequireAdmin(), func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		if err := updateRequestStatusStr(ctx, cli, c.Params("row"), "อนุมัติ"); err != nil {
			return c.Status(500).SendString(err.Error())
		}
		return c.JSON(fiber.Map{"ok": true})
	})

	app.Post("/api/requests/:row/reject", auth.RequireAdmin(), func(c *fiber.Ctx) error {
		ctx := context.Background()
		cli, err := getClients(ctx)
		if err != nil {
			return c.Status(500).SendString(err.Error())
		}
		if err := updateRequestStatusStr(ctx, cli, c.Params("row"), "ปฏิเสธ"); err != nil {
			return c.Status(500).SendString(err.Error())
		}
		return c.JSON(fiber.Map{"ok": true})
	})

	return app
}

func getClients(ctx context.Context) (*sheets.Client, error) {
	creds := os.Getenv("GOOGLE_CREDENTIALS_JSON")
	invID := os.Getenv("SHEET_ID_INVENTORY")
	invName := os.Getenv("SHEET_NAME_INVENTORY")
	reqID := os.Getenv("SHEET_ID_REQUESTS")
	reqName := os.Getenv("SHEET_NAME_REQUESTS")
	return sheets.New(ctx, creds, invID, invName, reqID, reqName)
}

// ===== helpers ===== (คัดลอกจากโค้ดเดิมให้มาอยู่ใน package server)
func readInventory(ctx context.Context, cli *sheets.Client, keyword string) ([]models.EquipmentItem, error) {
	rows, err := cli.ReadAll(ctx, cli.InventoryID, cli.InventoryName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []models.EquipmentItem{}, nil
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[h] = i
	}
	get := func(r []string, k string) string {
		if p, ok := idx[k]; ok && p < len(r) {
			return r[p]
		}
		return ""
	}

	byName := map[string]*models.EquipmentItem{}
	for _, r := range rows[1:] {
		if len(r) == 0 {
			continue
		}
		name := get(r, "ชื่อ")
		if name == "" {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(name), keyword) {
			continue
		}
		it := byName[name]
		if it == nil {
			it = &models.EquipmentItem{ID: slugify(name), Name: name, Units: []models.EquipmentUnit{}}
			byName[name] = it
		}
		u := models.EquipmentUnit{MachineNo: get(r, "หมายเลขเครื่อง"), SerialNumber: get(r, "Serial number"), Status: models.EquipmentStatus(get(r, "สถานะ")), Defects: get(r, "รอยตำหนิ"), Note: get(r, "หมายเหตุ")}
		it.Units = append(it.Units, u)
	}
	items := make([]models.EquipmentItem, 0, len(byName))
	for _, v := range byName {
		items = append(items, *v)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

func mapAllocationsByName(ctx context.Context, cli *sheets.Client, dateISO string) (map[string]int, error) {
	rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return map[string]int{}, nil
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[h] = i
	}
	get := func(r []string, k string) string {
		if p, ok := idx[k]; ok && p < len(r) {
			return r[p]
		}
		return ""
	}

	itemCols := []int{}
	for name, p := range idx {
		if strings.HasPrefix(name, "อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่") {
			itemCols = append(itemCols, p)
		}
	}

	alloc := map[string]int{}
	for i := 1; i < len(rows); i++ {
		r := rows[i]
		if len(r) == 0 {
			continue
		}
		if get(r, "วันที่เข้ารับอุปกรณ์") != dateISO {
			continue
		}
		status := get(r, "สถานะ")
		if status == "คืนของแล้ว" || status == "ปฏิเสธ" {
			continue
		}
		for _, p := range itemCols {
			if p < len(r) {
				name := strings.TrimSpace(r[p])
				if name != "" {
					alloc[strings.ToLower(name)]++
				}
			}
		}
	}
	return alloc, nil
}

//func readRequests(ctx context.Context, cli *sheets.Client, date string) ([]models.BorrowRequest, error) {
//	rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
//	if err != nil {
//		return nil, err
//	}
//	if len(rows) == 0 {
//		return []models.BorrowRequest{}, nil
//	}
//	idx := map[string]int{}
//	for i, h := range rows[0] {
//		idx[h] = i
//	}
//	get := func(r []string, k string) string {
//		if p, ok := idx[k]; ok && p < len(r) {
//			return r[p]
//		}
//		return ""
//	}
//
//	itemCols := []int{}
//	for name, p := range idx {
//		if strings.HasPrefix(name, "อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่") {
//			itemCols = append(itemCols, p)
//		}
//	}
//	out := []models.BorrowRequest{}
//	for i := 1; i < len(rows); i++ {
//		r := rows[i]
//		if len(r) == 0 {
//			continue
//		}
//		if date != "" && get(r, "วันที่เข้ารับอุปกรณ์") != date {
//			continue
//		}
//		items := []string{}
//		for _, p := range itemCols {
//			if p < len(r) {
//				s := strings.TrimSpace(r[p])
//				if s != "" {
//					items = append(items, s)
//				}
//			}
//		}
//		out = append(out, models.BorrowRequest{
//			RowIndex:         i + 1,
//			Timestamp:        get(r, "Timestamp"),
//			AgreePolicy:      get(r, "ข้าพเจ้าได้อ่านกฎระเบียบ และยอมรับทำตามเงื่อนไขตามกฎระเบียบที่ได้เขียนไว้"),
//			Grade:            get(r, "ชั้นปีการศึกษา"),
//			ReceiveDate:      get(r, "วันที่เข้ารับอุปกรณ์"),
//			ReceiveTime:      get(r, "เวลาเข้ารับอุปกรณ์ (หากมาไม่ทัน จะถือว่าสละสิทธิ์)"),
//			Status:           get(r, "สถานะ"),
//			Remark:           get(r, "หมายเหตุ"),
//			Fullname:         get(r, "ชื่อ - สกุล"),
//			StudentID:        get(r, "รหัสนักศึกษา"),
//			Phone:            get(r, "เบอร์ติดต่อ"),
//			Members:          get(r, "สมาชิกภายในกลุ่ม"),
//			Subject:          get(r, "รายวิชาที่ใช้อุปกรณ์"),
//			SubjectOther:     get(r, "รายวิชาที่ไม่มีในตัวเลือกด้านบน"),
//			Teacher:          get(r, "อาจารย์ประจำวิชา"),
//			Items:            items,
//			AttachFormURL:    get(r, "แนบแบบฟอร์มหรือเอกสารการขอยืมอุปกรณ์"),
//			AttachStudentURL: get(r, "แนบรูปบัตรนักศึกษา (ไฟล์รูปภาพ) *ชื่อ-นามสกุล ผู้ยืม ต้องตรงกับบนบัตรนักศึกษา"),
//		})
//	}
//	return out, nil
//}

func readRequests(ctx context.Context, cli *sheets.Client, date string) ([]models.BorrowRequest, error) {
	rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []models.BorrowRequest{}, nil
	}

	header := rows[0]
	// index คอลัมน์ฟิลด์หลัก
	idx := map[string]int{}
	for i, h := range header {
		idx[h] = i
	}
	get := func(r []string, k string) string {
		if p, ok := idx[k]; ok && p < len(r) {
			return strings.TrimSpace(r[p])
		}
		return ""
	}

	// ✅ คู่ชื่อ+serial ของอุปกรณ์
	pairs := buildRequestPairs(header)

	out := []models.BorrowRequest{}
	for i := 1; i < len(rows); i++ {
		r := rows[i]
		if len(r) == 0 {
			continue
		}
		if date != "" && get(r, "วันที่เข้ารับอุปกรณ์") != date {
			continue
		}

		// เดิม: เก็บชื่ออย่างเดียว
		namesOnly := []string{}
		// ใหม่: เก็บคู่ชื่อ+serial
		itemsDetail := []models.RequestedItem{}

		for _, p := range pairs {
			name := ""
			serial := ""
			if p.nameIdx >= 0 && p.nameIdx < len(r) {
				name = strings.TrimSpace(r[p.nameIdx])
			}
			if p.serialIdx >= 0 && p.serialIdx < len(r) {
				serial = strings.TrimSpace(r[p.serialIdx])
			}
			if name != "" {
				namesOnly = append(namesOnly, name)
				itemsDetail = append(itemsDetail, models.RequestedItem{Name: name, Serial: serial})
			}
		}

		out = append(out, models.BorrowRequest{
			RowIndex:         i + 1,
			Timestamp:        get(r, "Timestamp"),
			AgreePolicy:      get(r, "ข้าพเจ้าได้อ่านกฎระเบียบ และยอมรับทำตามเงื่อนไขตามกฎระเบียบที่ได้เขียนไว้"),
			Grade:            get(r, "ชั้นปีการศึกษา"),
			ReceiveDate:      get(r, "วันที่เข้ารับอุปกรณ์"),
			ReceiveTime:      get(r, "เวลาเข้ารับอุปกรณ์ (หากมาไม่ทัน จะถือว่าสละสิทธิ์)"),
			Status:           get(r, "สถานะ"),
			Remark:           get(r, "หมายเหตุ"),
			Fullname:         get(r, "ชื่อ - สกุล"),
			StudentID:        get(r, "รหัสนักศึกษา"),
			Phone:            get(r, "เบอร์ติดต่อ"),
			Members:          get(r, "สมาชิกภายในกลุ่ม"),
			Subject:          get(r, "รายวิชาที่ใช้อุปกรณ์"),
			SubjectOther:     get(r, "รายวิชาที่ไม่มีในตัวเลือกด้านบน"),
			Teacher:          get(r, "อาจารย์ประจำวิชา"),
			Items:            namesOnly,   // compatibility เดิม
			ItemsDetail:      itemsDetail, // ✅ ใหม่: ชื่อ + serial
			AttachFormURL:    get(r, "แนบแบบฟอร์มหรือเอกสารการขอยืมอุปกรณ์"),
			AttachStudentURL: get(r, "แนบรูปบัตรนักศึกษา (ไฟล์รูปภาพ) *ชื่อ-นามสกุล ผู้ยืม ต้องตรงกับบนบัตรนักศึกษา"),
		})
	}
	return out, nil
}

func updateRequestStatusStr(ctx context.Context, cli *sheets.Client, rowStr, status string) error {
	rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[h] = i
	}
	col, ok := idx["สถานะ"]
	if !ok {
		return nil
	}
	row := 0
	for _, ch := range rowStr {
		if ch < '0' || ch > '9' {
			return fmt.Errorf("invalid row")
		}
		row = row*10 + int(ch-'0')
	}
	return cli.UpdateCell(ctx, cli.RequestsID, cli.RequestsName, row, col+1, status)
}

func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// สำหรับ Inventory (เดิม)
var headerAliases = map[string][]string{
	"name":    {"ชื่อ", "ชื่ออุปกรณ์", "equipment", "item", "รายการ"},
	"machine": {"หมายเลขเครื่อง", "no", "machineno", "number", "เครื่อง", "หมายเลข"},
	"serial":  {"serialnumber", "serialno", "serial", "ซีเรียล", "รหัสเครื่อง"},
	"status":  {"สถานะ", "status"},
	"defects": {"รอยตำหนิ", "defect", "defects", "สภาพ"},
	"note":    {"หมายเหตุ", "หมายเหต", "note", "notes", "comment"},
}

func buildIndex(header []string) map[string]int {
	idx := map[string]int{}
	byNorm := map[string]int{}
	for i, h := range header {
		byNorm[norm(h)] = i
	}
	for key, aliases := range headerAliases {
		for _, a := range aliases {
			if p, ok := byNorm[norm(a)]; ok {
				idx[key] = p
				break
			}
		}
	}
	return idx
}

// ✅ ใหม่: หาอินเด็กซ์คอลัมน์สำหรับ Requests แบบคู่ ชื่อ + serial ต่อชิ้น
// รูปแบบหัวคอลัมน์ตัวอย่าง:
// - "อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่ 1"
// - "serial อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่ 1"
// จะรองรับทั้งตัวเลขไทย/ช่องว่างปลีกย่อยด้วยการทำ normalize ง่ายๆ

type reqPair struct{ nameIdx, serialIdx int }

func buildRequestPairs(header []string) []reqPair {
	// map key จากหัวชื่ออุปกรณ์ → index
	nameCols := map[string]int{}
	serialCols := map[string]int{}
	for i, h := range header {
		n := norm(h)
		if strings.HasPrefix(n, norm("อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่")) {
			nameCols[n] = i
		}
		if strings.HasPrefix(n, norm("serial อุปกรณ์สำหรับงานผลิตสื่อชิ้นที่")) ||
			strings.HasPrefix(n, norm("serialอุปกรณ์สำหรับงานผลิตสื่อชิ้นที่")) {
			// เอาส่วนหลังจากคำว่า serial ออก เพื่อจับคู่กับชื่อคอลัมน์ด้านบน
			key := strings.TrimPrefix(n, norm("serial "))
			serialCols[key] = i
		}
	}
	// จับคู่ตาม key เดียวกัน (คีย์คือหัวคอลัมน์แบบ normalize หลังตัดคำว่า serial)
	pairs := []reqPair{}
	for key, nameIdx := range nameCols {
		sIdx := -1
		if v, ok := serialCols[key]; ok {
			sIdx = v
		}
		pairs = append(pairs, reqPair{nameIdx: nameIdx, serialIdx: sIdx})
	}
	// เรียงตาม index เพื่อคาดเดาลำดับได้
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].nameIdx < pairs[j].nameIdx })
	return pairs
}

type Allocation struct {
	ByNameSerials map[string]map[string]bool
	ByNameCount   map[string]int
}

func mapAllocationsAdvanced(ctx context.Context, cli *sheets.Client, dateISO string) (*Allocation, error) {
	rows, err := cli.ReadAll(ctx, cli.RequestsID, cli.RequestsName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return &Allocation{map[string]map[string]bool{}, map[string]int{}}, nil
	}

	header := rows[0]
	idx := map[string]int{}
	for i, h := range header {
		idx[h] = i
	}
	get := func(r []string, k string) string {
		if p, ok := idx[k]; ok && p < len(r) {
			return strings.TrimSpace(r[p])
		}
		return ""
	}
	pairs := buildRequestPairs(header)

	alloc := &Allocation{ByNameSerials: map[string]map[string]bool{}, ByNameCount: map[string]int{}}

	for i := 1; i < len(rows); i++ {
		r := rows[i]
		if len(r) == 0 {
			continue
		}
		if get(r, "วันที่เข้ารับอุปกรณ์") != dateISO {
			continue
		}
		status := get(r, "สถานะ")
		if status == "คืนของแล้ว" || status == "ปฏิเสธ" {
			continue
		}

		for _, p := range pairs {
			name := ""
			serial := ""
			if p.nameIdx >= 0 && p.nameIdx < len(r) {
				name = strings.TrimSpace(r[p.nameIdx])
			}
			if name == "" {
				continue
			}
			lname := strings.ToLower(name)
			if p.serialIdx >= 0 && p.serialIdx < len(r) {
				serial = strings.TrimSpace(r[p.serialIdx])
			}
			if serial != "" {
				if _, ok := alloc.ByNameSerials[lname]; !ok {
					alloc.ByNameSerials[lname] = map[string]bool{}
				}
				alloc.ByNameSerials[lname][strings.ToLower(serial)] = true
			} else {
				alloc.ByNameCount[lname]++
			}
		}
	}
	return alloc, nil
}

func equipmentAvailability(c *fiber.Ctx) error {
	ctx := context.Background()
	cli, err := getClients(ctx)
	if err != nil {
		return c.Status(500).SendString(err.Error())
	}
	dateISO := c.Query("dateISO")
	keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))
	items, err := readInventory(ctx, cli, keyword)
	if err != nil {
		return c.Status(500).SendString(err.Error())
	}

	if dateISO != "" {
		alloc, _ := mapAllocationsAdvanced(ctx, cli, dateISO)
		for i := range items {
			// 1) ตัด unit ที่ถูกจองแบบระบุ serial ออกไปก่อน
			lname := strings.ToLower(items[i].Name)
			reservedSerials := alloc.ByNameSerials[lname]
			if len(reservedSerials) > 0 {
				kept := make([]models.EquipmentUnit, 0, len(items[i].Units))
				for _, u := range items[i].Units {
					if u.Status != models.StatusReady {
						kept = append(kept, u)
						continue
					}
					if _, hit := reservedSerials[strings.ToLower(u.SerialNumber)]; hit {
						// ตัด unit นี้ออก (ถือว่าไม่ว่างในวันนั้น)
						continue
					}
					kept = append(kept, u)
				}
				items[i].Units = kept
			}
			// 2) หักจำนวนคงเหลือด้วยการจองที่ยังไม่ระบุ serial
			if cnt := alloc.ByNameCount[lname]; cnt > 0 {
				ready := 0
				for _, u := range items[i].Units {
					if u.Status == models.StatusReady {
						ready++
					}
				}
				balance := ready - cnt
				if balance < 0 {
					balance = 0
				}
				if balance < ready {
					newUnits := make([]models.EquipmentUnit, 0, len(items[i].Units))
					keptReady := 0
					for _, u := range items[i].Units {
						if u.Status == models.StatusReady {
							if keptReady < balance {
								newUnits = append(newUnits, u)
								keptReady++
							}
						} else {
							newUnits = append(newUnits, u)
						}
					}
					items[i].Units = newUnits
				}
			}
		}
	}

	return c.JSON(items)
}
