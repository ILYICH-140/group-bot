package domain

type Group struct {
	ID      int64
	Title   string
	ChatID  int64
	TopicID int
}

// HasTopic — привязан ли топик для публикации очередей.
func (g Group) HasTopic() bool {
	return g.ChatID != 0 && g.TopicID != 0
}
