package content

// ContentSource 描述一个可用的内容源。
type ContentSource struct {
	Type            string        `json:"type"`
	Name            string        `json:"name"`
	Description     string        `json:"description"`
	Category        string        `json:"category"`
	SampleOutput    string        `json:"sample_output"`
	TemplateSnippet string        `json:"template_snippet"`
	ConfigFields    []ConfigField `json:"config_fields,omitempty"`
}

// ConfigField 描述内容源的可选配置项。
type ConfigField struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Type    string   `json:"type"` // string | select
	Options []string `json:"options,omitempty"`
	Default string   `json:"default,omitempty"`
}
