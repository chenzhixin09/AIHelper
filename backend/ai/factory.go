package ai

import (
	"context"
	"log"
	"os"
	"strings"
	"sync"
)

const (
	defaultModelType = "dashscope"
)

// AIModelFactory 维护模型单例缓存，按 modelType 路由。
type AIModelFactory struct {
	defaultModelType string
	models           map[string]AIModel
}

var (
	globalFactory *AIModelFactory
	factoryOnce   sync.Once
)

func GetGlobalFactory() *AIModelFactory {
	factoryOnce.Do(func() {
		globalFactory = buildFactory(context.Background())
	})
	return globalFactory
}

func buildFactory(ctx context.Context) *AIModelFactory {
	factory := &AIModelFactory{
		defaultModelType: parseDefaultModelType(),
		models:           make(map[string]AIModel),
	}

	if model, err := NewDashScopeModel(ctx); err != nil {
		log.Printf("ai factory: skip dashscope model, reason=%v", err)
	} else {
		factory.models["dashscope"] = model
	}

	if model, err := NewOpenAIModel(ctx); err != nil {
		log.Printf("ai factory: skip openai model, reason=%v", err)
	} else {
		factory.models["openai"] = model
	}

	if len(factory.models) == 0 {
		log.Println("ai factory: no available model configured")
		return factory
	}

	if _, ok := factory.models[factory.defaultModelType]; !ok {
		log.Printf("ai factory: default model_type=%s unavailable, fallback to first available", factory.defaultModelType)
		for modelType := range factory.models {
			factory.defaultModelType = modelType
			break
		}
	}

	log.Printf("ai factory initialized, default=%s, total=%d", factory.defaultModelType, len(factory.models))
	return factory
}

func (f *AIModelFactory) Get(modelType string) AIModel {
	if len(f.models) == 0 {
		return nil
	}

	key := strings.ToLower(strings.TrimSpace(modelType))
	if key != "" {
		if model, ok := f.models[key]; ok {
			return model
		}
	}

	return f.models[f.defaultModelType]
}

func parseDefaultModelType() string {
	modelType := strings.ToLower(strings.TrimSpace(os.Getenv("AI_DEFAULT_MODEL_TYPE")))
	if modelType == "" {
		return defaultModelType
	}
	return modelType
}
