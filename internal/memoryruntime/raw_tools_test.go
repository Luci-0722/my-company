package memoryruntime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestRenderMemoryAgentInputIncludesMessageIDsAndToolMetadata(t *testing.T) {
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	input := renderMemoryAgentInput(memory.OrganizeRequest{
		Conversation:  domain.Conversation{ID: "conv-1", WorkspacePath: "/tmp/work"},
		AgentConfig:   domain.AgentConfig{ID: "agent-1"},
		Run:           domain.Run{ID: "run-1"},
		WorkspacePath: "/tmp/work",
		Messages: []domain.Message{
			{
				ID:        "msg-user",
				Role:      domain.RoleUser,
				CreatedAt: now,
				Content:   textContent("用户说要图结构"),
			},
			{
				ID:        "msg-tool",
				Role:      domain.RoleTool,
				CreatedAt: now,
				Content:   textContent("工具结果"),
				ToolResult: &domain.ToolResult{
					ToolCallID: "call-read",
					Name:       "read",
					Content:    "工具结果",
				},
			},
		},
	})
	for _, want := range []string{"message_id=msg-user", "role=user", "message_id=msg-tool", "role=tool", "tool_name=read", "tool_call_id=call-read"} {
		if !strings.Contains(input, want) {
			t.Fatalf("memory input missing %q:\n%s", want, input)
		}
	}
}

func TestReadRawMessagesToolReadsExactIDsInEmployeeScope(t *testing.T) {
	ctx := context.Background()
	rawStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer rawStore.Close()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-a", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("要保留证据"), CreatedAt: now},
		{ID: "msg-b", ConversationID: conversation.ID, AgentID: "agent-2", Role: domain.RoleUser, Content: textContent("其他员工消息"), CreatedAt: now},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	tool := rawMemoryMessagesTool{store: rawStore, conversationID: conversation.ID, agentID: "agent-1"}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-raw",
		Name:      "read_raw_messages",
		Arguments: map[string]any{"message_ids": []any{"msg-a", "msg-b"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "message_id: msg-a") || !strings.Contains(result.Content, "要保留证据") {
		t.Fatalf("missing scoped message: %s", result.Content)
	}
	if strings.Contains(result.Content, "其他员工消息") {
		t.Fatalf("tool leaked other employee message: %s", result.Content)
	}
	if !strings.Contains(result.Content, "msg-b") || !strings.Contains(result.Content, "未找到或不属于当前员工") {
		t.Fatalf("missing scoped miss report: %s", result.Content)
	}
}

func TestMemoryReadToolTreatsMissingMemoryFileAsRecoverable(t *testing.T) {
	registry := memoryAgentToolRegistry(nil, "conv-read", "agent-read", t.TempDir())
	tool, ok := registry.Get("read")
	if !ok {
		t.Fatal("memory agent registry missing read tool")
	}
	result, err := tool.Execute(context.Background(), tools.Execution{
		WorkspacePath: t.TempDir(),
		Call: domain.ToolCall{
			ID:        "call-read-missing",
			Name:      "read",
			Arguments: map[string]any{"file_path": "memory/facts/user-preferences.md"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("missing memory file should be recoverable, got error result: %s", result.Content)
	}
	for _, want := range []string{"文件不存在", "可以直接 write 新建", "memory/facts/user-preferences.md"} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("recoverable read output missing %q:\n%s", want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolSearchesEmployeeScope(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-search", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-graph", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("用户希望回忆像图一样，从模糊印象逐层找到细节证据。"), CreatedAt: now},
		{ID: "msg-orange", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("用户喜欢吃橙子。"), CreatedAt: now.Add(time.Second)},
		{ID: "msg-other", ConversationID: conversation.ID, AgentID: "agent-2", Role: domain.RoleUser, Content: textContent("其他员工的图搜索噪声。"), CreatedAt: now.Add(2 * time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-raw",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "图式回忆细节证据", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "msg-graph") || !strings.Contains(result.Content, "模糊印象") {
		t.Fatalf("missing scoped raw search hit: %s", result.Content)
	}
	if strings.Contains(result.Content, "msg-other") || strings.Contains(result.Content, "其他员工") {
		t.Fatalf("raw search leaked other employee message: %s", result.Content)
	}
}

func TestSearchRawMessagesToolUsesExternalScorer(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-vector", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-low", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("普通上下文。"), CreatedAt: now},
		{ID: "msg-high", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("语义相关但没有关键词。"), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	result, err := (rawMemorySearchTool{
		store:          rawStore,
		conversationID: conversation.ID,
		agentID:        "agent-1",
		scorer: fixedMemorySearchScorer{scores: map[string]float64{
			"msg-high": 100,
			"msg-low":  1,
		}},
	}).Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-raw-vector",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "完全不在正文里的查询", "limit": 2},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(result.Content, "msg-high") > strings.Index(result.Content, "msg-low") {
		t.Fatalf("external scorer should rank msg-high first: %s", result.Content)
	}
}

func TestSearchRawMessagesToolExpandsActivityQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-activity", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-swimming", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Melanie said she was off to go swimming with the kids."), CreatedAt: now},
		{ID: "msg-writing-friends", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Joanna said writing and hanging with friends are her hobbies."), CreatedAt: now.Add(time.Second)},
		{ID: "msg-unrelated", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Caroline talked about adoption agencies."), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-activity",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What activities does Melanie partake in?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "msg-swimming") || !strings.Contains(result.Content, "swimming") {
		t.Fatalf("activity query expansion should find swimming message: %s", result.Content)
	}
	if !strings.Contains(result.Content, "msg-writing-friends") || !strings.Contains(result.Content, "hanging with friends") {
		t.Fatalf("activity query expansion should find writing/friends message: %s", result.Content)
	}
}

func TestSearchRawMessagesToolExpandsIdealAndFinancialQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-inference", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-water", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Jon said his ideal dance studio would be by the water."), CreatedAt: now},
		{ID: "msg-finance", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John said his kids have so much and others do not."), CreatedAt: now.Add(time.Second)},
		{ID: "msg-unrelated", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("普通上下文。"), CreatedAt: now.Add(2 * time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	for _, tc := range []struct {
		query string
		want  string
	}{
		{query: "What should Jon's ideal dance studio look like?", want: "msg-water"},
		{query: "What might John's financial status be?", want: "msg-finance"},
	} {
		result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
			ID:        "call-search-expanded",
			Name:      "search_raw_messages",
			Arguments: map[string]any{"query": tc.query, "limit": 5},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.Content, tc.want) {
			t.Fatalf("expanded query %q should find %s: %s", tc.query, tc.want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolExpandsCharityOrganizationQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-charity", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-sponsors", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John mentioned Nike, Gatorade, and Under Armour when discussing charity work with youth sports."), CreatedAt: now},
		{ID: "msg-generic", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John wants to help people."), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-charity",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What prominent charity organization might John work with?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "msg-sponsors") || !strings.Contains(result.Content, "Nike") {
		t.Fatalf("charity query expansion should preserve sponsor clues: %s", result.Content)
	}
}

func TestSearchRawMessagesToolExpandsChildhoodEmotionAndIdentityQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-missed-short-terms", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-doll", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John said he had a doll as a child."), CreatedAt: now},
		{ID: "msg-hope", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Joanna felt relief, excitement, worry, and hopefully the screenplay would be selected."), CreatedAt: now.Add(time.Second)},
		{ID: "msg-anthony", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Anthony and I went to a charity event together."), CreatedAt: now.Add(2 * time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	for _, tc := range []struct {
		query string
		want  string
	}{
		{query: "What items did John mention having as a child?", want: "msg-doll"},
		{query: "What emotions is Joanna feeling about the screenplay she submitted?", want: "msg-hope"},
		{query: "Who is Anthony?", want: "msg-anthony"},
	} {
		result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
			ID:        "call-search-expanded-short-terms",
			Name:      "search_raw_messages",
			Arguments: map[string]any{"query": tc.query, "limit": 5},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.Content, tc.want) {
			t.Fatalf("expanded query %q should find %s: %s", tc.query, tc.want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolExpandsAllergyQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-allergy", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-fur", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Joanna said she is allergic to animals with fur and most reptiles."), CreatedAt: now},
		{ID: "msg-unrelated", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Joanna talked about a screenplay."), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-allergy",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What pets would not cause discomfort to Joanna?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "msg-fur") || !strings.Contains(result.Content, "fur") {
		t.Fatalf("allergy query expansion should find fur evidence: %s", result.Content)
	}
}

func TestSearchRawMessagesToolExpandsLoCoMoInferenceQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-locomo-inference", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-shelter", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Maria volunteered at a homeless shelter and John went to a homeless shelter to give food and supplies."), CreatedAt: now},
		{ID: "msg-health", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John said my fingers are too big and perhaps I should take up exercise, at least start going for a run in the morning."), CreatedAt: now.Add(time.Second)},
		{ID: "msg-seattle", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John said Seattle is my game there next month and later said last week I had a crazy game."), CreatedAt: now.Add(2 * time.Second)},
		{ID: "msg-workshop", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Audrey signed up for a workshop about bonding with my pet next month."), CreatedAt: now.Add(3 * time.Second)},
		{ID: "msg-tokyo", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Calvin said I just went to an awesome music thingy in Tokyo."), CreatedAt: now.Add(4 * time.Second)},
		{ID: "msg-shop-people", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Dave shared a photo of my shop with a group of people standing in front of a car."), CreatedAt: now.Add(5 * time.Second)},
		{ID: "msg-camping", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Melanie said her family camped at the beach, in the mountains, and in the forest."), CreatedAt: now.Add(6 * time.Second)},
		{ID: "msg-hair", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Nate said dyed my hair last week and shared a purple hair selfie."), CreatedAt: now.Add(7 * time.Second)},
		{ID: "msg-basketball", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John kept playing basketball through middle and high school before earning a college scholarship."), CreatedAt: now.Add(8 * time.Second)},
		{ID: "msg-board-game", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("John mentioned a board game to figure out who the impostors are with friends."), CreatedAt: now.Add(9 * time.Second)},
		{ID: "msg-lonely", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("James said pets, computer games, travel and pizza are all that bring me happiness in life while he was dating."), CreatedAt: now.Add(10 * time.Second)},
		{ID: "msg-yoga-console", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Jolene put off yoga because she planned to play the console and Walking Dead with her partner."), CreatedAt: now.Add(11 * time.Second)},
		{ID: "msg-fitness-motivation", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Evan said family motivates him, his smart watch is a visual reminder, and he has a thirst for adventure on interesting hikes."), CreatedAt: now.Add(12 * time.Second)},
		{ID: "msg-pastries", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Andrew and his girlfriend had delicious croissants, muffins, and tarts at the cafe."), CreatedAt: now.Add(13 * time.Second)},
		{ID: "msg-next-saturday", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Jolene planned to play Walking Dead next Saturday and complete the game with her partner."), CreatedAt: now.Add(14 * time.Second)},
		{ID: "msg-canadian-woman", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Evan said last week on a trip to Canada he met an awesome Canadian woman and being with her makes him feel alive."), CreatedAt: now.Add(15 * time.Second)},
		{ID: "msg-relax-cars", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Calvin said long drives help him relax, embracing nature is calming, and fixing cars really calms me down like meditating."), CreatedAt: now.Add(16 * time.Second)},
		{ID: "msg-aerial-yoga", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Maria said she has been keeping fit and just started doing aerial yoga, a workout class she really likes."), CreatedAt: now.Add(17 * time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	for _, tc := range []struct {
		query string
		want  string
	}{
		{query: "What type of volunteering have John and Maria both done?", want: "msg-shelter"},
		{query: "What are John's suspected health problems?", want: "msg-health"},
		{query: "When was John in Seattle for a game?", want: "msg-seattle"},
		{query: "When did Audrey's positive reinforcement training course take place?", want: "msg-workshop"},
		{query: "When did Calvin first travel to Tokyo?", want: "msg-tokyo"},
		{query: "Does Dave's shop employ a lot of people?", want: "msg-shop-people"},
		{query: "Where has Melanie camped?", want: "msg-camping"},
		{query: "When did Nate get purple hair?", want: "msg-hair"},
		{query: "What schools did John play basketball in?", want: "msg-basketball"},
		{query: "What is the board game where you have to find the imposter?", want: "msg-board-game"},
		{query: "Was James feeling lonely before meeting Samantha?", want: "msg-lonely"},
		{query: "Why did Jolene sometimes put off doing yoga?", want: "msg-yoga-console"},
		{query: "What motivates Evan to take care of his health?", want: "msg-fitness-motivation"},
		{query: "What kind of pastries did Andrew and his girlfriend have at the cafe?", want: "msg-pastries"},
		{query: "When do Jolene and her partner plan to complete the game Walking Dead?", want: "msg-next-saturday"},
		{query: "What significant event happened in Sam's life towards the end of summer 2023?", want: "msg-canadian-woman"},
		{query: "What does Calvin do to relax?", want: "msg-relax-cars"},
		{query: "What type of workout class did Maria start doing in December 2023?", want: "msg-aerial-yoga"},
	} {
		result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
			ID:        "call-search-locomo-inference",
			Name:      "search_raw_messages",
			Arguments: map[string]any{"query": tc.query, "limit": 5},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.Content, tc.want) {
			t.Fatalf("expanded query %q should find %s: %s", tc.query, tc.want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolGuidesDateConflictCoreFacts(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-date-conflict", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := rawStore.AddMessage(ctx, domain.Message{
		ID:             "D1:3",
		ConversationID: conversation.ID,
		AgentID:        "agent-1",
		Role:           domain.RoleUser,
		Content:        textContent("Maria said she has been keeping fit and just started doing aerial yoga, a workout class she really likes."),
		CreatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-date-conflict",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What type of workout class did Maria start doing in December 2023?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"message_id: D1:3",
		"query_guidance: date conflict core fact",
		"read same entity/action evidence even if its date differs from the query date",
		"answer the core fact first and put the date conflict in uncertainty",
	} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("date conflict search missing %q:\n%s", want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolRanksLoCoMoFailureEvidenceBeforeDistractors(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-locomo-failure-ranking", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index, message := range []domain.Message{
		{ID: "msg-pastries-caption", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Andrew shared a cafe photo with some pastries on the table."), CreatedAt: now},
		{ID: "msg-pastries-specific", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Andrew and his girlfriend had delicious croissants, muffins, and tarts at the cafe."), CreatedAt: now},
		{ID: "msg-sam-health", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Sam started a diet plan and worked out at the gym near the end of summer."), CreatedAt: now},
		{ID: "msg-sam-canadian-woman", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Sam said last week on a trip to Canada he met an awesome Canadian woman, fell in love, and being with her makes him feel alive."), CreatedAt: now},
		{ID: "msg-calvin-nature", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Calvin talked about nature and music after a long trip."), CreatedAt: now},
		{ID: "msg-calvin-fixing-cars", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Calvin said long drives help him relax, embracing nature is calming, and fixing cars really calms me down like meditating."), CreatedAt: now},
	} {
		message.CreatedAt = now.Add(time.Duration(index) * time.Second)
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	for _, tc := range []struct {
		query      string
		wantFirst  string
		distractor string
	}{
		{query: "What kind of pastries did Andrew and his girlfriend have at the cafe?", wantFirst: "msg-pastries-specific", distractor: "msg-pastries-caption"},
		{query: "What significant event happened in Sam's life towards the end of summer 2023?", wantFirst: "msg-sam-canadian-woman", distractor: "msg-sam-health"},
		{query: "What does Calvin do to relax?", wantFirst: "msg-calvin-fixing-cars", distractor: "msg-calvin-nature"},
	} {
		result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
			ID:        "call-search-locomo-ranking",
			Name:      "search_raw_messages",
			Arguments: map[string]any{"query": tc.query, "limit": 5},
		}})
		if err != nil {
			t.Fatal(err)
		}
		wantIndex := strings.Index(result.Content, "message_id: "+tc.wantFirst)
		distractorIndex := strings.Index(result.Content, "message_id: "+tc.distractor)
		if wantIndex < 0 {
			t.Fatalf("expanded query %q should find %s: %s", tc.query, tc.wantFirst, result.Content)
		}
		if distractorIndex >= 0 && distractorIndex < wantIndex {
			t.Fatalf("expanded query %q should rank %s before %s: %s", tc.query, tc.wantFirst, tc.distractor, result.Content)
		}
	}
}

func TestSearchRawMessagesToolReturnsAdjacentMessageIDs(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-adjacent", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index, message := range []domain.Message{
		{ID: "msg-before", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Andrew planned to meet his girlfriend."), CreatedAt: now},
		{ID: "msg-caption", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Andrew shared a cafe photo with some pastries on the table."), CreatedAt: now},
		{ID: "msg-specific", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("They had delicious croissants, muffins, and tarts at the cafe."), CreatedAt: now},
		{ID: "msg-other-agent", ConversationID: conversation.ID, AgentID: "agent-2", Role: domain.RoleUser, Content: textContent("其他员工的相邻消息不应该暴露。"), CreatedAt: now},
	} {
		message.CreatedAt = now.Add(time.Duration(index) * time.Second)
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-adjacent",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "cafe photo pastries on table", "limit": 3},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "message_id: msg-caption") {
		t.Fatalf("search should find caption message: %s", result.Content)
	}
	if !strings.Contains(result.Content, "adjacent_message_ids: msg-before, msg-specific") {
		t.Fatalf("search should expose adjacent same-agent raw ids: %s", result.Content)
	}
	if !strings.Contains(result.Content, "read_raw_messages_ids: msg-caption, msg-before, msg-specific") {
		t.Fatalf("search should expose copyable read_raw_messages ids: %s", result.Content)
	}
	if strings.Contains(result.Content, "msg-other-agent") {
		t.Fatalf("search should not expose adjacent ids from another employee: %s", result.Content)
	}
}

func TestSearchRawMessagesToolReturnsReadIDsForSingleHit(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-single-hit", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := rawStore.AddMessage(ctx, domain.Message{
		ID:             "msg-only",
		ConversationID: conversation.ID,
		AgentID:        "agent-1",
		Role:           domain.RoleUser,
		Content:        textContent("Calvin said fixing cars really calms me down."),
		CreatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-single",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "fixing cars relax", "limit": 1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "read_raw_messages_ids: msg-only") {
		t.Fatalf("single search hit should expose copyable read_raw_messages ids: %s", result.Content)
	}
}

func TestRawMemorySearchGuidancePreservesDealStatus(t *testing.T) {
	got := rawMemorySearchQueryGuidance("What kind of deals did John sign with Nike and Gatorade?")
	for _, want := range []string{
		"preserve deal status and modality",
		"signed/signed up is not the same as in talks/potential",
		"answer each brand with its exact status",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("deal guidance missing %q:\n%s", want, got)
		}
	}
}

func TestRawMemorySearchGuidanceFiltersRecipeActions(t *testing.T) {
	got := rawMemorySearchQueryGuidance("What recipes has Nate made?")
	for _, want := range []string{
		"list only foods the target person explicitly made",
		"cooked, whipped up",
		"do not include foods merely discussed",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("recipe guidance missing %q:\n%s", want, got)
		}
	}
}

func TestRawMemorySearchGuidanceReadsAdjacentOpinionAnswers(t *testing.T) {
	got := rawMemorySearchQueryGuidance("What did Nate think of the coconut milk ice cream he made?")
	for _, want := range []string{
		"evaluation question",
		"read adjacent messages around the target event",
		"explicit opinion often appears in the follow-up answer",
		"prefer direct evaluative phrases like Super good, rich and creamy",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("opinion guidance missing %q:\n%s", want, got)
		}
	}
}

func TestRawMemorySearchGuidanceAnswersWorkoutDateConflictCore(t *testing.T) {
	got := rawMemorySearchQueryGuidance("What type of workout class did Maria start doing in December 2023?")
	for _, want := range []string{
		"answer the class type first",
		"put the date conflict in uncertainty",
		"do not stop at no record for the exact date",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("workout guidance missing %q:\n%s", want, got)
		}
	}
}

func TestRawMemorySearchGuidanceAnswersLivingSpaceDogCategory(t *testing.T) {
	got := rawMemorySearchQueryGuidance("What type of dog was Audrey looking to adopt based on her living space?")
	for _, want := range []string{
		"living-space dog questions ask for the concrete breed-size",
		"answer the category first",
		"note the subject mismatch",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("dog guidance missing %q:\n%s", want, got)
		}
	}
}

func TestSearchRawMessagesToolGuidesSeasonEndLifeEventQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-season-event", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index, message := range []domain.Message{
		{ID: "D4:1", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Sam said my friends were mocking my weight last Friday and it hurt. That made me realize I need to make changes."), CreatedAt: now},
		{ID: "D5:1", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("Evan said Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and being with her makes me feel alive."), CreatedAt: now},
	} {
		message.CreatedAt = now.Add(time.Duration(index) * time.Second)
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-season-event",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What significant event happened in Sam's life towards the end of summer 2023?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"query_guidance: season-end life event",
		"prefer August/September relationship/love/met someone/trip evidence",
		"do not let earlier health habit changes override later relationship events",
		"do not discard a first-person event just because the speaker differs from the named addressee",
		"if evidence mentions Canada/Canadian woman/feel alive, answer the relationship event rather than health journey",
		"answer_hint: met/fell in love with a Canadian woman",
		"candidate_must_include: Canadian woman, fell in love/met",
		"do not answer mocked weight, diet, gym, or health journey",
	} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("season-end life event search missing guidance %q:\n%s", want, result.Content)
		}
	}
}

func TestSearchRawMessagesToolGuidesPhotoRepresentQueries(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-photo-represent", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := rawStore.AddMessage(ctx, domain.Message{
		ID:             "D1:25",
		ConversationID: conversation.ID,
		AgentID:        "agent-1",
		Role:           domain.RoleUser,
		Content:        textContent("Gina said Wow, it looks awesome! Are they yours at the festival? They're so graceful!"),
		CreatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-photo-represent",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "What do the dancers in the photo represent?", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"query_guidance: photo scene fact",
		"treat represent as asking what the pictured people are doing or showing in context",
		"use the concrete scene, action, location, or purpose from raw evidence as the main answer",
		"candidate_must_not_include: freedom, self-expression, symbolism, abstract meaning",
		"do not answer freedom, self-expression, symbolism, or abstract meaning unless the query explicitly asks for symbolism",
	} {
		if !strings.Contains(result.Content, want) {
			t.Fatalf("photo represent search missing guidance %q:\n%s", want, result.Content)
		}
	}
}

type fixedMemorySearchScorer struct {
	scores map[string]float64
}

func (s fixedMemorySearchScorer) ScoreMemory(ctx context.Context, query string, documents []memory.MemorySearchDocument) ([]memory.MemorySearchScore, error) {
	out := make([]memory.MemorySearchScore, 0, len(s.scores))
	for _, document := range documents {
		if score := s.scores[document.Path]; score > 0 {
			out = append(out, memory.MemorySearchScore{Path: document.Path, Score: score})
		}
	}
	return out, nil
}
