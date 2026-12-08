package webhook

// WebhookPayload 统一的 Prometheus/Grafana webhook payload
type WebhookPayload struct {
	Version           string            `json:"version"`
	Status            string            `json:"status"`
	Receiver          string            `json:"receiver"`
	Alerts            []*WebhookAlert   `json:"alerts"`
	GroupLabels       map[string]string `json:"groupLabels"`
	CommonLabels      map[string]string `json:"commonLabels"`
	CommonAnnotations map[string]string `json:"commonAnnotations"`
	ExternalURL       string            `json:"externalURL"`
	GroupKey          string            `json:"groupKey"`
	TruncatedAlerts   int64             `json:"truncatedAlerts"`

	// Grafana 专属
	Title   string `json:"title"`
	Message string `json:"message"`
	State   string `json:"state"`
	OrgID   int    `json:"orgId"`

	// Alertmanager 专属
	NotificationReason string `json:"notification_reason"`
}

// WebhookAlert 单条告警
type WebhookAlert struct {
	Status       string             `json:"status"`
	Labels       map[string]string  `json:"labels"`
	Annotations  map[string]string  `json:"annotations"`
	StartsAt     string             `json:"startsAt"`
	EndsAt       string             `json:"endsAt"`
	GeneratorURL string             `json:"generatorURL"`
	Fingerprint  string             `json:"fingerprint"`
	Values       map[string]float64 `json:"values"`
	SilenceURL   string             `json:"silenceURL"`
	DashboardURL string             `json:"dashboardURL"`
	PanelURL     string             `json:"panelURL"`
	ImageURL     string             `json:"imageURL"`
}

func (p *WebhookPayload) GetVersion() string {
	if p == nil {
		return ""
	}
	return p.Version
}

func (p *WebhookPayload) GetStatus() string {
	if p == nil {
		return ""
	}
	return p.Status
}

func (p *WebhookPayload) GetReceiver() string {
	if p == nil {
		return ""
	}
	return p.Receiver
}

func (p *WebhookPayload) GetAlerts() []*WebhookAlert {
	if p == nil {
		return nil
	}
	return p.Alerts
}

func (p *WebhookPayload) GetExternalURL() string {
	if p == nil {
		return ""
	}
	return p.ExternalURL
}

func (p *WebhookPayload) GetGroupKey() string {
	if p == nil {
		return ""
	}
	return p.GroupKey
}

func (p *WebhookPayload) GetTitle() string {
	if p == nil {
		return ""
	}
	return p.Title
}

func (p *WebhookPayload) GetMessage() string {
	if p == nil {
		return ""
	}
	return p.Message
}

func (p *WebhookPayload) GetState() string {
	if p == nil {
		return ""
	}
	return p.State
}

func (a *WebhookAlert) GetStatus() string {
	if a == nil {
		return ""
	}
	return a.Status
}

func (a *WebhookAlert) GetGeneratorURL() string {
	if a == nil {
		return ""
	}
	return a.GeneratorURL
}

func (a *WebhookAlert) GetStartsAt() string {
	if a == nil {
		return ""
	}
	return a.StartsAt
}
