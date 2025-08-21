package models

type EquipmentStatus string

const (
	StatusReady       EquipmentStatus = "พร้อมใช้งาน"
	StatusUnavailable EquipmentStatus = "ไม่พร้อมใช้งาน"
	StatusInDept      EquipmentStatus = "ใช้งานในภาควิชา"
)

type EquipmentUnit struct {
	MachineNo    string          `json:"machineNo"`
	SerialNumber string          `json:"serialNumber"`
	Status       EquipmentStatus `json:"status"`
	Defects      string          `json:"defects,omitempty"`
	Note         string          `json:"note,omitempty"`
}
type EquipmentItem struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	CoverURL string          `json:"coverUrl,omitempty"`
	Details  string          `json:"details,omitempty"`
	Units    []EquipmentUnit `json:"units"`
}
type RequestedItem struct {
	Name   string `json:"name"`
	Serial string `json:"serial,omitempty"`
}

type BorrowRequest struct {
	RowIndex     int    `json:"rowIndex"`
	Timestamp    string `json:"timestamp"`
	AgreePolicy  string `json:"agreePolicy"`
	Grade        string `json:"grade"`
	ReceiveDate  string `json:"receiveDate"`
	ReceiveTime  string `json:"receiveTime"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
	Fullname     string `json:"fullname"`
	StudentID    string `json:"studentId"`
	Phone        string `json:"phone"`
	Members      string `json:"members"`
	Subject      string `json:"subject"`
	SubjectOther string `json:"subjectOther"`
	Teacher      string `json:"teacher"`

	Items []string `json:"items"`

	ItemsDetail []RequestedItem `json:"itemsDetail"`

	AttachFormURL    string `json:"attachFormUrl"`
	AttachStudentURL string `json:"attachStudentCardUrl"`
}
