package dto

// ChannelResponse 通道响应
type ChannelResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Config      string `json:"config"`
	RefId       *uint  `json:"refId,omitempty"`
	Status      uint   `json:"status"`
	IsDefault   bool   `json:"isDefault"`
	CreatorId   string `json:"creatorId,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// ChannelTypeInfoResponse 通道类型信息
type ChannelTypeInfoResponse struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	ConfigSchema string `json:"configSchema"`
}

// MsgTemplateResponse 消息模板响应
type MsgTemplateResponse struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	TemplateContent string `json:"templateContent"`
	Variables       string `json:"variables"`
	Category        string `json:"category"`
	Description     string `json:"description"`
	IsDefault       bool   `json:"isDefault"`
	CreatorId       string `json:"creatorId,omitempty"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// TaskTimerResponse 定时任务响应
type TaskTimerResponse struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	JobKey            string `json:"jobKey"`
	SpecialData       string `json:"specialData"`
	Status            string `json:"status"`
	HolidayTactics    string `json:"holidayTactics"`
	TemplateId        int64  `json:"templateId"`
	ChannelId         int64  `json:"channelId"`
	Variables         string `json:"variables"`
	TriggerTime       int64  `json:"triggerTime,omitempty"`
	TriggerToken      string `json:"triggerToken,omitempty"`
	Username          string `json:"username,omitempty"`
	DigestWindowHours int    `json:"digestWindowHours"`
	CreatedAt         int64  `json:"createdAt"`
	UpdatedAt         int64  `json:"updatedAt"`
}

// SendLogResponse 发送日志响应
type SendLogResponse struct {
	ID           int64  `json:"id"`
	TaskId       uint   `json:"taskId"`
	Status       string `json:"status"`
	StatusCode   int    `json:"statusCode"`
	ErrorMsg     string `json:"errorMsg"`
	PlatformType uint   `json:"platformType"`
	MsgType      string `json:"msgType"`
	WebhookUrl   string `json:"webhookUrl"`
	RequestBody  string `json:"requestBody"`
	ResponseBody string `json:"responseBody"`
	Payload      string `json:"payload"`
	Duration     int64  `json:"duration"`
	RetryCount   int    `json:"retryCount"`
	ChannelId    uint   `json:"channelId"`
	ChannelName  string `json:"channelName"`
	TemplateId   uint   `json:"templateId"`
	CreatedAt    string `json:"createdAt"`
}

// BotInfoResponse 机器人响应
type BotInfoResponse struct {
	BotId     string `json:"botId"`
	Name      string `json:"name"`
	Desc      string `json:"desc"`
	BotType   uint   `json:"botType"`
	Status    uint64 `json:"status"`
	BotConfig string `json:"botConfig"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// BotTypeResponse 平台类型响应
type BotTypeResponse struct {
	ID               uint   `json:"id"`
	Name             string `json:"name"`
	Type             uint   `json:"type"`
	Desc             string `json:"desc"`
	DemoInfo         string `json:"demoInfo"`
	Icon             string `json:"icon"`
	ConfigSchema     string `json:"configSchema"`
	PayloadTemplates string `json:"payloadTemplates"`
	DefaultHeaders   string `json:"defaultHeaders"`
	HttpMethod       string `json:"httpMethod"`
	SignatureMethod  string `json:"signatureMethod"`
	IsSystem         bool   `json:"isSystem"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}
