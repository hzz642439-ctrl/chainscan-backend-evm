package model

import "strings"

// GetTopics 将分散的 Topic 字段聚合成数组并清理空格
func (l *Log) GetTopics() []string {
	var topics []string
	if t := strings.TrimSpace(l.Topic0); t != "" { topics = append(topics, t) }
	if t := strings.TrimSpace(l.Topic1); t != "" { topics = append(topics, t) }
	if t := strings.TrimSpace(l.Topic2); t != "" { topics = append(topics, t) }
	if t := strings.TrimSpace(l.Topic3); t != "" { topics = append(topics, t) }
	return topics
}