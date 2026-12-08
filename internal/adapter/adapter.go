package adapter

import (
	"sync"
)

type MsgType string

const (
	MsgTypeText     MsgType = "text"
	MsgTypeMarkdown MsgType = "markdown"
)

// AdapterManager TemplateAdapter 生命周期管理（按 bot_type 分组缓存）。
// 库化边界：只依赖 BotTypeView，DB 加载由 octopus 装配层完成（svc 注入 BotTypeView 集合）。
type AdapterManager struct {
	mu       sync.RWMutex
	adapters map[uint]*TemplateAdapter
	names    map[string]*TemplateAdapter
}

var defaultManager *AdapterManager

func NewAdapterManager() *AdapterManager {
	return &AdapterManager{
		adapters: make(map[uint]*TemplateAdapter),
		names:    make(map[string]*TemplateAdapter),
	}
}

// LoadFromBotTypes 以平台类型视图集合初始化（替换既有全部条目）
func (m *AdapterManager) LoadFromBotTypes(botTypes []BotTypeView) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adapters = make(map[uint]*TemplateAdapter, len(botTypes))
	m.names = make(map[string]*TemplateAdapter, len(botTypes)*3)
	for _, bt := range botTypes {
		ta, err := NewTemplateAdapter(bt)
		if err != nil {
			continue
		}
		m.adapters[bt.GetType()] = ta
		m.names[bt.GetName()] = ta
	}
}

func (m *AdapterManager) Reload(botType BotTypeView) error {
	ta, err := NewTemplateAdapter(botType)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.adapters[botType.GetType()]; ok && old != nil {
		if oldBT := old.GetBotType(); oldBT != nil {
			delete(m.names, oldBT.GetName())
		}
	}
	m.adapters[botType.GetType()] = ta
	m.names[botType.GetName()] = ta
	return nil
}

func (m *AdapterManager) Unregister(typeId uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.adapters[typeId]; ok && old != nil {
		if oldBT := old.GetBotType(); oldBT != nil {
			delete(m.names, oldBT.GetName())
		}
	}
	delete(m.adapters, typeId)
}

func (m *AdapterManager) Get(typeId uint) *TemplateAdapter {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.adapters[typeId]
}

func SetDefaultManager(m *AdapterManager) {
	defaultManager = m
}

func GetDefaultManager() *AdapterManager {
	return defaultManager
}
