package memoryruntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"

	"github.com/kljensen/snowball/english"
)

const (
	loCoMoDatasetURL               = "https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json"
	loCoMoMemoryAgentMaxIterations = 24
)

type loCoMoDataset struct {
	Samples []loCoMoSample
}

type loCoMoSample struct {
	ID       string
	Speakers []string
	Messages []loCoMoMessage
	QA       []loCoMoQA
}

type loCoMoMessage struct {
	ID      string
	Session int
	Date    string
	Speaker string
	Text    string
}

type loCoMoQA struct {
	Question      string
	Answer        string
	Evidence      []string
	Category      int
	CategoryLabel string
}

type loCoMoEvalSummary struct {
	StartedAt           time.Time
	FinishedAt          time.Time
	RunID               string
	GitCommit           string
	DatasetSource       string
	DatasetSHA256       string
	Model               string
	SampleIDs           []string
	QuestionRegex       string
	SampleOffset        int
	SampleLimit         int
	QAOffset            int
	QALimit             int
	MessageLimit        int
	MinAccuracy         float64
	MinCategoryAccuracy float64
	Results             []loCoMoEvalResult
	Notes               []string
}

type loCoMoEvalResult struct {
	SampleID              string
	Question              loCoMoQA
	EvidenceText          string
	CandidateEvidenceText string
	Recall                string
	JudgeScore            int
	JudgeReason           string
	OrganizeDuration      time.Duration
	RecallDurationMS      int64
	JudgeDurationMS       int64
	Error                 string
}

type loCoMoEvalAccuracy struct {
	Passed int
	Total  int
}

type loCoMoStandardQASummary struct {
	StartedAt     time.Time
	FinishedAt    time.Time
	RunID         string
	GitCommit     string
	DatasetSource string
	DatasetSHA256 string
	Model         string
	SampleIDs     []string
	QuestionRegex string
	SampleOffset  int
	SampleLimit   int
	QAOffset      int
	QALimit       int
	MessageLimit  int
	MinF1         float64
	MinEM         float64
	Results       []loCoMoStandardQAResult
	Notes         []string
}

type loCoMoStandardQAResult struct {
	SampleID         string
	Question         loCoMoQA
	Prediction       string
	Recall           string
	ExactMatch       bool
	F1               float64
	EvidenceText     string
	OrganizeDuration time.Duration
	RecallDurationMS int64
	Error            string
}

type loCoMoStandardQAMetrics struct {
	Total           int
	ExactMatches    int
	F1Sum           float64
	Errors          int
	AverageOrganize time.Duration
	AverageRecallMS int64
}

type loCoMoStandardQAProgressOptions struct {
	ReportPath       string
	ResultsJSONLPath string
}

type loCoMoStandardQAProgressWriter struct {
	options loCoMoStandardQAProgressOptions
	written int
}

type loCoMoStandardQAJSONLResult struct {
	RunID              string   `json:"run_id"`
	GitCommit          string   `json:"git_commit"`
	DatasetSource      string   `json:"dataset_source"`
	DatasetSHA256      string   `json:"dataset_sha256"`
	Model              string   `json:"model"`
	SampleID           string   `json:"sample_id"`
	Question           string   `json:"question"`
	Answer             string   `json:"answer"`
	Prediction         string   `json:"prediction"`
	ExactMatch         bool     `json:"exact_match"`
	OfficialF1         float64  `json:"official_f1"`
	TokenF1            float64  `json:"token_f1"`
	Category           int      `json:"category"`
	CategoryLabel      string   `json:"category_label"`
	Evidence           []string `json:"evidence"`
	Error              string   `json:"error,omitempty"`
	OrganizeDurationMS int64    `json:"organize_duration_ms"`
	RecallDurationMS   int64    `json:"recall_duration_ms"`
	FinishedAt         string   `json:"finished_at"`
}

type rawLoCoMoSample struct {
	SampleID     string                     `json:"sample_id"`
	Conversation map[string]json.RawMessage `json:"conversation"`
	QA           []rawLoCoMoQA              `json:"qa"`
}

type rawLoCoMoTurn struct {
	DialogID string          `json:"dia_id"`
	Speaker  string          `json:"speaker"`
	Text     string          `json:"text"`
	Caption  json.RawMessage `json:"blip_caption"`
}

type rawLoCoMoQA struct {
	Question string          `json:"question"`
	Answer   json.RawMessage `json:"answer"`
	Evidence []string        `json:"evidence"`
	Category int             `json:"category"`
}

func parseLoCoMoDataset(data []byte) (loCoMoDataset, error) {
	var rawSamples []rawLoCoMoSample
	if err := json.Unmarshal(data, &rawSamples); err != nil {
		return loCoMoDataset{}, err
	}
	dataset := loCoMoDataset{Samples: make([]loCoMoSample, 0, len(rawSamples))}
	for index, rawSample := range rawSamples {
		sample := loCoMoSample{
			ID:       strings.TrimSpace(rawSample.SampleID),
			Messages: normalizeLoCoMoMessages(rawSample.Conversation),
			QA:       normalizeLoCoMoQA(rawSample.QA),
		}
		if sample.ID == "" {
			sample.ID = fmt.Sprintf("locomo-%02d", index+1)
		}
		sample.Speakers = loCoMoSpeakers(rawSample.Conversation)
		dataset.Samples = append(dataset.Samples, sample)
	}
	return dataset, nil
}

func normalizeLoCoMoMessages(conversation map[string]json.RawMessage) []loCoMoMessage {
	sessionNumbers := make([]int, 0)
	for key := range conversation {
		if number, ok := loCoMoSessionNumber(key); ok {
			sessionNumbers = append(sessionNumbers, number)
		}
	}
	sort.Ints(sessionNumbers)
	messages := make([]loCoMoMessage, 0)
	for _, number := range sessionNumbers {
		date := loCoMoSessionDate(conversation, number)
		var turns []rawLoCoMoTurn
		if err := json.Unmarshal(conversation[fmt.Sprintf("session_%d", number)], &turns); err != nil {
			continue
		}
		for _, turn := range turns {
			text := strings.TrimSpace(turn.Text)
			caption := normalizeLoCoMoCaption(turn.Caption)
			if text == "" && caption != "" {
				text = "图片内容：" + caption
			}
			if text == "" {
				continue
			}
			if caption != "" && !strings.Contains(text, caption) {
				text += "\n图片描述：" + caption
			}
			messages = append(messages, loCoMoMessage{
				ID:      strings.TrimSpace(turn.DialogID),
				Session: number,
				Date:    date,
				Speaker: strings.TrimSpace(turn.Speaker),
				Text:    fmt.Sprintf("[%s session_%d] %s：%s", date, number, strings.TrimSpace(turn.Speaker), text),
			})
		}
	}
	return messages
}

func normalizeLoCoMoCaption(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text)
	}
	var texts []string
	if err := json.Unmarshal(raw, &texts); err == nil {
		parts := make([]string, 0, len(texts))
		for _, item := range texts {
			if strings.TrimSpace(item) != "" {
				parts = append(parts, strings.TrimSpace(item))
			}
		}
		return strings.Join(parts, "；")
	}
	return ""
}

var loCoMoSessionPattern = regexp.MustCompile(`^session_(\d+)$`)

func loCoMoSessionNumber(key string) (int, bool) {
	match := loCoMoSessionPattern.FindStringSubmatch(key)
	if len(match) != 2 {
		return 0, false
	}
	number, err := strconv.Atoi(match[1])
	return number, err == nil
}

func loCoMoSessionDate(conversation map[string]json.RawMessage, number int) string {
	var date string
	if err := json.Unmarshal(conversation[fmt.Sprintf("session_%d_date_time", number)], &date); err == nil {
		return strings.TrimSpace(date)
	}
	return fmt.Sprintf("session_%d", number)
}

func loCoMoSpeakers(conversation map[string]json.RawMessage) []string {
	var speakers []string
	for _, key := range []string{"speaker_a", "speaker_b"} {
		var speaker string
		if err := json.Unmarshal(conversation[key], &speaker); err == nil && strings.TrimSpace(speaker) != "" {
			speakers = append(speakers, strings.TrimSpace(speaker))
		}
	}
	return speakers
}

func normalizeLoCoMoQA(rawQuestions []rawLoCoMoQA) []loCoMoQA {
	questions := make([]loCoMoQA, 0, len(rawQuestions))
	for _, rawQuestion := range rawQuestions {
		question := strings.TrimSpace(rawQuestion.Question)
		if question == "" {
			continue
		}
		questions = append(questions, loCoMoQA{
			Question:      question,
			Answer:        normalizeLoCoMoAnswer(rawQuestion.Answer),
			Evidence:      append([]string(nil), rawQuestion.Evidence...),
			Category:      rawQuestion.Category,
			CategoryLabel: loCoMoCategoryLabel(rawQuestion.Category),
		})
	}
	return questions
}

func normalizeLoCoMoAnswer(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text)
	}
	var texts []string
	if err := json.Unmarshal(raw, &texts); err == nil {
		parts := make([]string, 0, len(texts))
		for _, item := range texts {
			if strings.TrimSpace(item) != "" {
				parts = append(parts, strings.TrimSpace(item))
			}
		}
		return strings.Join(parts, "；")
	}
	var value any
	if err := json.Unmarshal(raw, &value); err == nil {
		return strings.TrimSpace(fmt.Sprint(value))
	}
	return strings.TrimSpace(string(raw))
}

func loCoMoCategoryLabel(category int) string {
	switch category {
	case 1:
		return "single-hop"
	case 2:
		return "temporal"
	case 3:
		return "multi-hop"
	case 4:
		return "open-domain"
	case 5:
		return "unanswerable"
	default:
		return fmt.Sprintf("category-%d", category)
	}
}

func runLoCoMoMemoryEval(ctx context.Context, client llm.Client, model string, dataset loCoMoDataset, datasetSource string, datasetSHA256 string, sampleIDs []string, questionRegex string, sampleOffset int, sampleLimit int, qaOffset int, qaLimit int, messageLimit int, minAccuracy float64, minCategoryAccuracy float64) loCoMoEvalSummary {
	startedAt := time.Now()
	questionRegex = strings.TrimSpace(questionRegex)
	summary := loCoMoEvalSummary{StartedAt: startedAt, RunID: loCoMoEvalRunID(startedAt), GitCommit: currentLoCoMoGitCommit(), DatasetSource: datasetSource, DatasetSHA256: datasetSHA256, Model: model, SampleIDs: normalizedLoCoMoSampleIDs(sampleIDs), QuestionRegex: questionRegex, SampleOffset: sampleOffset, SampleLimit: sampleLimit, QAOffset: qaOffset, QALimit: qaLimit, MessageLimit: messageLimit, MinAccuracy: minAccuracy, MinCategoryAccuracy: minCategoryAccuracy}
	var questionPattern *regexp.Regexp
	if questionRegex != "" {
		pattern, err := regexp.Compile(questionRegex)
		if err != nil {
			summary.Notes = append(summary.Notes, "question_regex 无效："+err.Error())
			summary.FinishedAt = time.Now()
			return summary
		}
		questionPattern = pattern
	}
	samples := sliceLoCoMoSamples(filterLoCoMoSamplesByID(dataset.Samples, summary.SampleIDs), sampleOffset, sampleLimit)
	for sampleIndex, sample := range samples {
		results, notes := runLoCoMoMemoryEvalSample(ctx, client, model, sample, sampleOffset+sampleIndex, questionPattern, qaOffset, qaLimit, messageLimit)
		summary.Results = append(summary.Results, results...)
		summary.Notes = append(summary.Notes, notes...)
	}
	summary.FinishedAt = time.Now()
	return summary
}

func runLoCoMoStandardQA(ctx context.Context, client llm.Client, model string, dataset loCoMoDataset, datasetSource string, datasetSHA256 string, sampleIDs []string, questionRegex string, sampleOffset int, sampleLimit int, qaOffset int, qaLimit int, messageLimit int, minF1 float64, minEM float64, progressOptions loCoMoStandardQAProgressOptions) loCoMoStandardQASummary {
	startedAt := time.Now()
	questionRegex = strings.TrimSpace(questionRegex)
	summary := loCoMoStandardQASummary{StartedAt: startedAt, RunID: loCoMoEvalRunID(startedAt), GitCommit: currentLoCoMoGitCommit(), DatasetSource: datasetSource, DatasetSHA256: datasetSHA256, Model: model, SampleIDs: normalizedLoCoMoSampleIDs(sampleIDs), QuestionRegex: questionRegex, SampleOffset: sampleOffset, SampleLimit: sampleLimit, QAOffset: qaOffset, QALimit: qaLimit, MessageLimit: messageLimit, MinF1: minF1, MinEM: minEM}
	var questionPattern *regexp.Regexp
	if questionRegex != "" {
		pattern, err := regexp.Compile(questionRegex)
		if err != nil {
			summary.Notes = append(summary.Notes, "question_regex 无效："+err.Error())
			summary.FinishedAt = time.Now()
			return summary
		}
		questionPattern = pattern
	}
	samples := sliceLoCoMoSamples(filterLoCoMoSamplesByID(dataset.Samples, summary.SampleIDs), sampleOffset, sampleLimit)
	progress := &loCoMoStandardQAProgressWriter{options: progressOptions}
	for sampleIndex, sample := range samples {
		resultCountBeforeSample := len(summary.Results)
		results, notes := runLoCoMoStandardQASample(ctx, client, model, sample, sampleOffset+sampleIndex, questionPattern, qaOffset, qaLimit, messageLimit, func(result loCoMoStandardQAResult) error {
			summary.Results = append(summary.Results, result)
			return progress.Flush(summary)
		})
		if len(results) > 0 && len(summary.Results) == resultCountBeforeSample {
			summary.Results = append(summary.Results, results...)
		}
		summary.Notes = append(summary.Notes, notes...)
	}
	summary.FinishedAt = time.Now()
	return summary
}

func runLoCoMoStandardQASample(ctx context.Context, client llm.Client, model string, sample loCoMoSample, sampleIndex int, questionPattern *regexp.Regexp, qaOffset int, qaLimit int, messageLimit int, onResult func(loCoMoStandardQAResult) error) ([]loCoMoStandardQAResult, []string) {
	results := make([]loCoMoStandardQAResult, 0)
	notes := make([]string, 0)
	emit := func(result loCoMoStandardQAResult) {
		results = append(results, result)
		if onResult == nil {
			return
		}
		if err := onResult(result); err != nil {
			notes = append(notes, "标准 QA 进度报告写入失败："+err.Error())
		}
	}
	messages := sample.Messages
	if messageLimit > 0 && messageLimit < len(messages) {
		messages = messages[:messageLimit]
	}
	evidenceIDs := map[string]bool{}
	evidenceTexts := map[string]string{}
	for _, message := range messages {
		evidenceIDs[message.ID] = true
		evidenceTexts[message.ID] = message.Text
	}
	questions := sliceLoCoMoQuestions(filterLoCoMoQuestionsByRegex(filterLoCoMoQAByEvidence(sample.QA, evidenceIDs), questionPattern), qaOffset, qaLimit)
	if len(questions) == 0 {
		return nil, []string{fmt.Sprintf("%s 没有 evidence 落在当前 message_limit 内的 QA", sample.ID)}
	}
	memoryHome, err := os.MkdirTemp("", "nocode-locomo-standard-qa-*")
	if err != nil {
		emit(loCoMoStandardQAResult{SampleID: sample.ID, Error: err.Error()})
		return results, notes
	}
	rawStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID:            domain.ID(fmt.Sprintf("conv-locomo-standard-%02d", sampleIndex+1)),
		Title:         "LoCoMo Standard QA " + sample.ID,
		WorkspacePath: memoryHome,
	}
	employee := domain.AgentConfig{
		ID:        "agent-locomo",
		Name:      "LoCoMo 标准 QA 员工",
		Enabled:   true,
		ModelName: model,
	}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		emit(loCoMoStandardQAResult{SampleID: sample.ID, Error: err.Error()})
		return results, notes
	}
	domainMessages := make([]domain.Message, 0, len(messages))
	for _, input := range messages {
		message := domain.Message{
			ID:             domain.ID(input.ID),
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleUser,
			Content:        textContent(input.Text),
			CreatedAt:      time.Now().UTC(),
		}
		if err := rawStore.AddMessage(ctx, message); err != nil {
			emit(loCoMoStandardQAResult{SampleID: sample.ID, Error: err.Error()})
			return results, notes
		}
		domainMessages = append(domainMessages, message)
	}
	parent := &runtime.Runtime{
		LLM:          client,
		Store:        rawStore,
		DefaultModel: model,
		Limits:       runtime.Limits{MaxIterations: loCoMoMemoryAgentMaxIterations, MaxToolCalls: 48, Timeout: 4 * time.Minute},
	}
	memoryAgent := RuntimeBackedMemoryAgent{
		Runtime:        parent,
		MemoryRootPath: memoryHome,
		Model:          model,
		MaxIterations:  loCoMoMemoryAgentMaxIterations,
		MaxToolCalls:   48,
	}
	parent.Memory = memoryAgent
	organizeStart := time.Now()
	if _, err := memoryAgent.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: domain.ID("run-locomo-standard-organize-" + sample.ID)},
		Messages:     domainMessages,
	}); err != nil {
		emit(loCoMoStandardQAResult{SampleID: sample.ID, Error: "organize: " + err.Error()})
		return results, notes
	}
	organizeDuration := time.Since(organizeStart)
	for _, question := range questions {
		result := loCoMoStandardQAResult{SampleID: sample.ID, Question: question, EvidenceText: renderLoCoMoEvidenceTexts(question.Evidence, evidenceTexts), OrganizeDuration: organizeDuration}
		recallStart := time.Now()
		recallResult, err := memoryAgent.RecallMemory(ctx, memory.RecallRequest{
			Conversation: conversation,
			AgentConfig:  employee,
			Query:        loCoMoStandardQARecallQuery(question.Question),
		})
		result.RecallDurationMS = time.Since(recallStart).Milliseconds()
		if err != nil {
			result.Error = "recall: " + err.Error()
			emit(result)
			continue
		}
		result.Recall = recallResult.Content
		result.Prediction = loCoMoPredictionFromRecall(recallResult.Content)
		result.ExactMatch = loCoMoStandardExactMatch(result.Prediction, question.Answer)
		result.F1 = loCoMoStandardF1(result.Prediction, question)
		emit(result)
	}
	return results, notes
}

func loCoMoStandardQARecallQuery(question string) string {
	return strings.TrimSpace(question) + `

LoCoMo-QA answer prediction protocol:
- In the "## 回忆结果" section, the first non-empty line must be the final answer only.
- Write the final answer in English, matching the wording style of the question when possible.
- Use the shortest sufficient span or comma-separated list.
- Answer only the slot asked by the question; do not add other attributes, activities, dates, motivations, or related facts even if they are true.
- For yes/no questions, the first answer line must be exactly Yes or No. If the question asks whether both/all/every named subject satisfies a condition, answer Yes only when direct evidence supports every required subject; otherwise answer No.
- For "when" questions, prefer the most specific absolute date, month, or year that can be derived from evidence and session dates. Do not include relative phrases such as "last year" or explanatory parentheses in the first answer line.
- Keep the subject binding exact. If the question asks about one named person, do not answer with a fact that belongs to another person; if only another person's matching fact is found, answer I don't know.
- Keep the answer span clean: do not add parenthetical qualifiers such as "(suspected)" or "(inferred)" unless the question explicitly asks for uncertainty. For "why" or "what sparked" questions, answer only the cause, not the later consequence or goal.
- Prefer exact words from memory evidence when they directly answer the question.
- Prefer direct raw evidence whose action/object words match the question over broad topic summaries or inferred profile memories.
- If a broad memory conflicts with a direct raw quote, use the direct raw quote for the final answer.
- If there is no direct evidence for the requested slot, the first answer line must be exactly: I don't know
- Do not explain, translate into Chinese, add reasoning, add markdown emphasis, or include extra related facts in the first answer line.
- Put supporting evidence only after a separate "## 证据" heading.`
}

func loCoMoPreflightFailureSummary(model string, datasetSource string, datasetSHA256 string, sampleIDs []string, questionRegex string, sampleOffset int, sampleLimit int, qaOffset int, qaLimit int, messageLimit int, minAccuracy float64, minCategoryAccuracy float64, err error) loCoMoEvalSummary {
	startedAt := time.Now()
	summary := loCoMoEvalSummary{
		StartedAt:           startedAt,
		FinishedAt:          time.Now(),
		RunID:               loCoMoEvalRunID(startedAt),
		GitCommit:           currentLoCoMoGitCommit(),
		DatasetSource:       datasetSource,
		DatasetSHA256:       datasetSHA256,
		Model:               model,
		SampleIDs:           normalizedLoCoMoSampleIDs(sampleIDs),
		QuestionRegex:       strings.TrimSpace(questionRegex),
		SampleOffset:        sampleOffset,
		SampleLimit:         sampleLimit,
		QAOffset:            qaOffset,
		QALimit:             qaLimit,
		MessageLimit:        messageLimit,
		MinAccuracy:         minAccuracy,
		MinCategoryAccuracy: minCategoryAccuracy,
	}
	if err != nil {
		summary.Notes = append(summary.Notes, "模型预检失败："+err.Error())
	}
	return summary
}

func loCoMoEvalRunID(startedAt time.Time) string {
	if value := strings.TrimSpace(os.Getenv("NOCODE_MEMORY_LOCOMO_RUN_ID")); value != "" {
		return value
	}
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	return "locomo-" + startedAt.UTC().Format("20060102T150405.000000000Z")
}

func currentLoCoMoGitCommit() string {
	if value := strings.TrimSpace(os.Getenv("NOCODE_MEMORY_LOCOMO_GIT_COMMIT")); value != "" {
		return value
	}
	output, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return firstNonEmpty(strings.TrimSpace(string(output)), "unknown")
}

func loCoMoEvalErrors(summary loCoMoEvalSummary) []string {
	errors := make([]string, 0)
	for index, result := range summary.Results {
		message := strings.TrimSpace(result.Error)
		if message == "" {
			continue
		}
		question := strings.TrimSpace(result.Question.Question)
		if question == "" {
			question = fmt.Sprintf("result-%02d", index+1)
		}
		errors = append(errors, fmt.Sprintf("%s %s: %s", result.SampleID, question, message))
	}
	return errors
}

func loCoMoStandardQAErrors(summary loCoMoStandardQASummary) []string {
	errors := make([]string, 0)
	for index, result := range summary.Results {
		message := strings.TrimSpace(result.Error)
		if message == "" {
			continue
		}
		question := strings.TrimSpace(result.Question.Question)
		if question == "" {
			question = fmt.Sprintf("result-%02d", index+1)
		}
		errors = append(errors, fmt.Sprintf("%s %s: %s", result.SampleID, question, message))
	}
	return errors
}

func loCoMoEvalAccuracyForSummary(summary loCoMoEvalSummary) loCoMoEvalAccuracy {
	accuracy := loCoMoEvalAccuracy{}
	for _, result := range summary.Results {
		accuracy.Total++
		if result.JudgeScore == 1 {
			accuracy.Passed++
		}
	}
	return accuracy
}

func (a loCoMoEvalAccuracy) Percent() float64 {
	if a.Total <= 0 {
		return 0
	}
	return float64(a.Passed) * 100 / float64(a.Total)
}

func loCoMoEvalAccuracyFailure(summary loCoMoEvalSummary, minPercent float64) string {
	accuracy := loCoMoEvalAccuracyForSummary(summary)
	if accuracy.Total <= 0 {
		return fmt.Sprintf("LoCoMo 评测没有可计分结果，无法验证最低准确率 %.2f%%", minPercent)
	}
	if minPercent <= 0 {
		return ""
	}
	if accuracy.Percent() >= minPercent {
		return ""
	}
	return fmt.Sprintf("LoCoMo 准确率 %.2f%% 低于最低门槛 %.2f%%（%d/%d）", accuracy.Percent(), minPercent, accuracy.Passed, accuracy.Total)
}

func loCoMoEvalCategoryAccuracyFailure(summary loCoMoEvalSummary, minPercent float64) string {
	if minPercent <= 0 {
		return ""
	}
	byCategory := map[string]loCoMoEvalAccuracy{}
	for _, result := range summary.Results {
		category := firstNonEmpty(result.Question.CategoryLabel, "unknown")
		accuracy := byCategory[category]
		accuracy.Total++
		if result.JudgeScore == 1 {
			accuracy.Passed++
		}
		byCategory[category] = accuracy
	}
	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for _, category := range categories {
		accuracy := byCategory[category]
		if accuracy.Percent() < minPercent {
			return fmt.Sprintf("LoCoMo %s 准确率 %.2f%% 低于分类最低门槛 %.2f%%（%d/%d）", category, accuracy.Percent(), minPercent, accuracy.Passed, accuracy.Total)
		}
	}
	return ""
}

func loCoMoStandardQAFailure(summary loCoMoStandardQASummary) string {
	metrics := loCoMoStandardQAMetricsForSummary(summary)
	if metrics.Total <= 0 {
		return fmt.Sprintf("LoCoMo standard QA 没有可计分结果，无法验证最低 F1 %.2f%%", summary.MinF1)
	}
	if summary.MinF1 > 0 && metrics.F1Percent() < summary.MinF1 {
		return fmt.Sprintf("LoCoMo standard QA F1 %.2f%% 低于最低门槛 %.2f%%", metrics.F1Percent(), summary.MinF1)
	}
	if summary.MinEM > 0 && metrics.EMPercent() < summary.MinEM {
		return fmt.Sprintf("LoCoMo standard QA EM %.2f%% 低于最低门槛 %.2f%%", metrics.EMPercent(), summary.MinEM)
	}
	return ""
}

func loCoMoStandardQAMetricsForSummary(summary loCoMoStandardQASummary) loCoMoStandardQAMetrics {
	metrics := loCoMoStandardQAMetrics{Total: len(summary.Results)}
	if metrics.Total == 0 {
		return metrics
	}
	var organizeTotal time.Duration
	var recallTotal int64
	for _, result := range summary.Results {
		if strings.TrimSpace(result.Error) != "" {
			metrics.Errors++
		}
		if result.ExactMatch {
			metrics.ExactMatches++
		}
		metrics.F1Sum += result.F1
		organizeTotal += result.OrganizeDuration
		recallTotal += result.RecallDurationMS
	}
	metrics.AverageOrganize = organizeTotal / time.Duration(metrics.Total)
	metrics.AverageRecallMS = recallTotal / int64(metrics.Total)
	return metrics
}

func (m loCoMoStandardQAMetrics) F1Percent() float64 {
	if m.Total <= 0 {
		return 0
	}
	return m.F1Sum * 100 / float64(m.Total)
}

func (m loCoMoStandardQAMetrics) EMPercent() float64 {
	if m.Total <= 0 {
		return 0
	}
	return float64(m.ExactMatches) * 100 / float64(m.Total)
}

func loCoMoPredictionFromRecall(recall string) string {
	recall = strings.TrimSpace(recall)
	if recall == "" {
		return ""
	}
	lines := strings.Split(recall, "\n")
	inAnswer := false
	answerLines := make([]string, 0)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			if inAnswer {
				break
			}
			inAnswer = strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")) == "回忆结果"
			continue
		}
		if inAnswer && trimmed != "" {
			answerLines = append(answerLines, trimmed)
		}
	}
	if len(answerLines) == 0 {
		return firstNonEmpty(firstNonEmptyLine(lines...), recall)
	}
	return cleanLoCoMoPrediction(answerLines[0])
}

func firstNonEmptyLine(lines ...string) string {
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

func cleanLoCoMoPrediction(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "- ")
	text = strings.TrimPrefix(text, "* ")
	text = strings.TrimSpace(text)
	text = regexp.MustCompile(`\[\[raw:[^\]]+\]\]`).ReplaceAllString(text, "")
	text = regexp.MustCompile("`([^`]+)`").ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "**", "")
	text = strings.ReplaceAll(text, "__", "")
	return strings.TrimSpace(text)
}

func loCoMoStandardExactMatch(prediction string, gold string) bool {
	prediction = strings.Join(loCoMoStandardAnswerTokens(prediction), " ")
	if prediction == "" {
		return false
	}
	for _, candidate := range loCoMoGoldAnswerCandidates(gold) {
		if prediction == strings.Join(loCoMoStandardAnswerTokens(candidate), " ") {
			return true
		}
	}
	return false
}

func loCoMoStandardF1(prediction string, question loCoMoQA) float64 {
	switch question.Category {
	case 1:
		goldAnswers := splitLoCoMoCommaAnswers(question.Answer)
		if len(goldAnswers) == 0 {
			return 0
		}
		predictions := splitLoCoMoCommaAnswers(prediction)
		if len(predictions) == 0 {
			predictions = []string{prediction}
		}
		total := 0.0
		for _, gold := range goldAnswers {
			best := 0.0
			for _, item := range predictions {
				if score := loCoMoOfficialTokenF1(item, gold); score > best {
					best = score
				}
			}
			total += best
		}
		return total / float64(len(goldAnswers))
	case 3:
		candidates := loCoMoGoldAnswerCandidates(question.Answer)
		if len(candidates) == 0 {
			return 0
		}
		return loCoMoOfficialTokenF1(prediction, candidates[0])
	case 5:
		if strings.Contains(strings.ToLower(prediction), "i don't know") || strings.Contains(strings.ToLower(prediction), "i do not know") {
			return 1
		}
		return 0
	default:
		return loCoMoOfficialTokenF1(prediction, question.Answer)
	}
}

func loCoMoGoldAnswerCandidates(gold string) []string {
	parts := strings.FieldsFunc(gold, func(r rune) bool {
		return r == '；' || r == ';' || r == '\n'
	})
	candidates := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			candidates = append(candidates, strings.TrimSpace(part))
		}
	}
	if len(candidates) == 0 && strings.TrimSpace(gold) != "" {
		candidates = append(candidates, strings.TrimSpace(gold))
	}
	return candidates
}

func splitLoCoMoCommaAnswers(text string) []string {
	parts := strings.Split(text, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			out = append(out, strings.TrimSpace(part))
		}
	}
	return out
}

func loCoMoOfficialTokenF1(prediction string, gold string) float64 {
	return loCoMoTokenF1(loCoMoOfficialAnswerTokens(prediction), loCoMoOfficialAnswerTokens(gold))
}

func loCoMoOfficialAnswerTokens(text string) []string {
	tokens := loCoMoStandardAnswerTokens(text)
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if token == "and" {
			continue
		}
		out = append(out, english.Stem(token, false))
	}
	return out
}

func loCoMoStandardAnswerTokens(text string) []string {
	text = strings.ToLower(text)
	text = regexp.MustCompile(`\[\[raw:[^\]]+\]\]`).ReplaceAllString(text, " ")
	text = strings.ReplaceAll(text, "&", " and ")
	text = regexp.MustCompile(`[^\p{L}\p{N}]+`).ReplaceAllString(text, " ")
	words := strings.Fields(text)
	tokens := make([]string, 0, len(words))
	for _, word := range words {
		if word == "a" || word == "an" || word == "the" {
			continue
		}
		tokens = append(tokens, word)
	}
	return tokens
}

func loCoMoTokenF1(predictionTokens []string, goldTokens []string) float64 {
	if len(predictionTokens) == 0 || len(goldTokens) == 0 {
		return 0
	}
	goldCounts := make(map[string]int, len(goldTokens))
	for _, token := range goldTokens {
		goldCounts[token]++
	}
	common := 0
	for _, token := range predictionTokens {
		if goldCounts[token] > 0 {
			common++
			goldCounts[token]--
		}
	}
	if common == 0 {
		return 0
	}
	precision := float64(common) / float64(len(predictionTokens))
	recall := float64(common) / float64(len(goldTokens))
	return 2 * precision * recall / (precision + recall)
}

func runLoCoMoMemoryEvalSample(ctx context.Context, client llm.Client, model string, sample loCoMoSample, sampleIndex int, questionPattern *regexp.Regexp, qaOffset int, qaLimit int, messageLimit int) ([]loCoMoEvalResult, []string) {
	messages := sample.Messages
	if messageLimit > 0 && messageLimit < len(messages) {
		messages = messages[:messageLimit]
	}
	evidenceIDs := map[string]bool{}
	evidenceTexts := map[string]string{}
	for _, message := range messages {
		evidenceIDs[message.ID] = true
		evidenceTexts[message.ID] = message.Text
	}
	questions := sliceLoCoMoQuestions(filterLoCoMoQuestionsByRegex(filterLoCoMoQAByEvidence(sample.QA, evidenceIDs), questionPattern), qaOffset, qaLimit)
	if len(questions) == 0 {
		return nil, []string{fmt.Sprintf("%s 没有 evidence 落在当前 message_limit 内的 QA", sample.ID)}
	}
	memoryHome, err := os.MkdirTemp("", "nocode-locomo-memory-*")
	if err != nil {
		return []loCoMoEvalResult{{SampleID: sample.ID, Error: err.Error()}}, nil
	}
	rawStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID:            domain.ID(fmt.Sprintf("conv-locomo-%02d", sampleIndex+1)),
		Title:         "LoCoMo " + sample.ID,
		WorkspacePath: memoryHome,
	}
	employee := domain.AgentConfig{
		ID:        "agent-locomo",
		Name:      "LoCoMo 记忆评测员工",
		Enabled:   true,
		ModelName: model,
	}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		return []loCoMoEvalResult{{SampleID: sample.ID, Error: err.Error()}}, nil
	}
	domainMessages := make([]domain.Message, 0, len(messages))
	for _, input := range messages {
		message := domain.Message{
			ID:             domain.ID(input.ID),
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleUser,
			Content:        textContent(input.Text),
			CreatedAt:      time.Now().UTC(),
		}
		if err := rawStore.AddMessage(ctx, message); err != nil {
			return []loCoMoEvalResult{{SampleID: sample.ID, Error: err.Error()}}, nil
		}
		domainMessages = append(domainMessages, message)
	}
	parent := &runtime.Runtime{
		LLM:          client,
		Store:        rawStore,
		DefaultModel: model,
		Limits:       runtime.Limits{MaxIterations: loCoMoMemoryAgentMaxIterations, MaxToolCalls: 48, Timeout: 4 * time.Minute},
	}
	memoryAgent := RuntimeBackedMemoryAgent{
		Runtime:        parent,
		MemoryRootPath: memoryHome,
		Model:          model,
		MaxIterations:  loCoMoMemoryAgentMaxIterations,
		MaxToolCalls:   48,
	}
	parent.Memory = memoryAgent
	organizeStart := time.Now()
	if _, err := memoryAgent.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: domain.ID("run-locomo-organize-" + sample.ID)},
		Messages:     domainMessages,
	}); err != nil {
		return []loCoMoEvalResult{{SampleID: sample.ID, Error: "organize: " + err.Error()}}, nil
	}
	organizeDuration := time.Since(organizeStart)
	results := make([]loCoMoEvalResult, 0, len(questions))
	for _, question := range questions {
		result := loCoMoEvalResult{SampleID: sample.ID, Question: question, EvidenceText: renderLoCoMoEvidenceTexts(question.Evidence, evidenceTexts), OrganizeDuration: organizeDuration}
		recallStart := time.Now()
		recallResult, err := memoryAgent.RecallMemory(ctx, memory.RecallRequest{
			Conversation: conversation,
			AgentConfig:  employee,
			Query:        question.Question,
		})
		result.RecallDurationMS = time.Since(recallStart).Milliseconds()
		if err != nil {
			result.Error = "recall: " + err.Error()
			results = append(results, result)
			continue
		}
		result.Recall = recallResult.Content
		result.CandidateEvidenceText = renderLoCoMoCandidateEvidenceTexts(recallResult.Content, evidenceTexts)
		judgeStart := time.Now()
		score, reason, err := judgeLoCoMoAnswer(ctx, client, model, question, recallResult.Content, evidenceTexts)
		result.JudgeDurationMS = time.Since(judgeStart).Milliseconds()
		if err != nil {
			result.Error = "judge: " + err.Error()
		}
		result.JudgeScore = score
		result.JudgeReason = reason
		results = append(results, result)
	}
	return results, nil
}

func sliceLoCoMoSamples(samples []loCoMoSample, offset int, limit int) []loCoMoSample {
	if offset > 0 && offset < len(samples) {
		samples = samples[offset:]
	} else if offset >= len(samples) {
		samples = nil
	}
	if limit > 0 && limit < len(samples) {
		samples = samples[:limit]
	}
	return samples
}

func filterLoCoMoSamplesByID(samples []loCoMoSample, sampleIDs []string) []loCoMoSample {
	ids := normalizedLoCoMoSampleIDs(sampleIDs)
	if len(ids) == 0 {
		return samples
	}
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	filtered := make([]loCoMoSample, 0, len(samples))
	for _, sample := range samples {
		if allowed[sample.ID] {
			filtered = append(filtered, sample)
		}
	}
	return filtered
}

func normalizedLoCoMoSampleIDs(sampleIDs []string) []string {
	seen := map[string]bool{}
	ids := make([]string, 0, len(sampleIDs))
	for _, id := range sampleIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func sliceLoCoMoQuestions(questions []loCoMoQA, offset int, limit int) []loCoMoQA {
	if offset > 0 && offset < len(questions) {
		questions = questions[offset:]
	} else if offset >= len(questions) {
		questions = nil
	}
	if limit > 0 && limit < len(questions) {
		questions = questions[:limit]
	}
	return questions
}

func filterLoCoMoQuestionsByRegex(questions []loCoMoQA, pattern *regexp.Regexp) []loCoMoQA {
	if pattern == nil {
		return questions
	}
	filtered := make([]loCoMoQA, 0, len(questions))
	for _, question := range questions {
		if pattern.MatchString(question.Question) {
			filtered = append(filtered, question)
		}
	}
	return filtered
}

func filterLoCoMoQAByEvidence(questions []loCoMoQA, evidenceIDs map[string]bool) []loCoMoQA {
	filtered := make([]loCoMoQA, 0, len(questions))
	for _, question := range questions {
		if len(question.Evidence) == 0 {
			continue
		}
		allAvailable := true
		for _, evidence := range question.Evidence {
			if !evidenceIDs[evidence] {
				allAvailable = false
				break
			}
		}
		if allAvailable {
			filtered = append(filtered, question)
		}
	}
	return filtered
}

func judgeLoCoMoAnswer(ctx context.Context, client llm.Client, model string, question loCoMoQA, recall string, evidenceTexts map[string]string) (int, string, error) {
	if loCoMoRecallContainsStandardAnswer(question.Answer, recall) {
		return 1, "候选回答直接包含标准答案或等价日期（deterministic_match）。", nil
	}
	prompt := buildLoCoMoJudgePrompt(question, recall, evidenceTexts)
	text, err := completeLoCoMoText(ctx, client, model, []domain.Message{
		{ID: "locomo-judge-user", Role: domain.RoleUser, Content: textContent(prompt), CreatedAt: time.Now().UTC()},
	})
	if err != nil {
		return 0, "", err
	}
	score, reason := parseLoCoMoJudgeJSON(text)
	return score, reason, nil
}

func loCoMoRecallContainsStandardAnswer(answer string, recall string) bool {
	answer = strings.TrimSpace(answer)
	recall = strings.TrimSpace(recall)
	if answer == "" || recall == "" {
		return false
	}
	if strings.Contains(strings.ToLower(recall), strings.ToLower(answer)) {
		return true
	}
	answerDates := normalizedLoCoMoDateTokens(answer)
	if len(answerDates) == 0 {
		return false
	}
	recallDates := normalizedLoCoMoDateTokens(recall)
	for _, answerDate := range answerDates {
		for _, recallDate := range recallDates {
			if answerDate == recallDate {
				return true
			}
		}
	}
	return false
}

func normalizedLoCoMoDateTokens(text string) []string {
	lowered := strings.ToLower(text)
	monthNumbers := map[string]string{
		"january": "1", "jan": "1",
		"february": "2", "feb": "2",
		"march": "3", "mar": "3",
		"april": "4", "apr": "4",
		"may":  "5",
		"june": "6", "jun": "6",
		"july": "7", "jul": "7",
		"august": "8", "aug": "8",
		"september": "9", "sep": "9", "sept": "9",
		"october": "10", "oct": "10",
		"november": "11", "nov": "11",
		"december": "12", "dec": "12",
	}
	tokens := make([]string, 0)
	seen := map[string]bool{}
	add := func(year string, month string, day string) {
		token := fmt.Sprintf("%s-%s-%s", strings.TrimLeft(year, "0"), strings.TrimLeft(month, "0"), strings.TrimLeft(day, "0"))
		if token == "--" || seen[token] {
			return
		}
		seen[token] = true
		tokens = append(tokens, token)
	}
	for _, match := range regexp.MustCompile(`(\d{1,2})\s+([a-z]+)\s*,?\s+(\d{4})`).FindAllStringSubmatch(lowered, -1) {
		if month := monthNumbers[match[2]]; month != "" {
			add(match[3], month, match[1])
		}
	}
	for _, match := range regexp.MustCompile(`(\d{4})\s*年\s*(\d{1,2})\s*月\s*(\d{1,2})\s*日`).FindAllStringSubmatch(lowered, -1) {
		add(match[1], match[2], match[3])
	}
	for _, match := range regexp.MustCompile(`(\d{4})-(\d{1,2})-(\d{1,2})`).FindAllStringSubmatch(lowered, -1) {
		add(match[1], match[2], match[3])
	}
	return tokens
}

func buildLoCoMoJudgePrompt(question loCoMoQA, recall string, evidenceTexts map[string]string) string {
	return strings.Join([]string{
		"你是长期记忆评测裁判。请判断候选回答是否正确回答了问题。",
		"只输出 JSON：{\"score\":0或1,\"reason\":\"中文理由\"}。",
		"score=1 表示候选回答语义上包含标准答案；score=0 表示缺失、错误、矛盾或无法判断。",
		"如果标准答案和证据原文明显冲突，以证据原文为准；候选回答符合证据原文时仍判 score=1，并在 reason 中写明 gold_conflict。",
		"候选回答中 `[[raw:...]]` 引用的原文也属于可核验证据；如果候选的额外补充被候选引用证据直接支持，且没有改变问题询问维度或覆盖标准答案，不要只因为它不在标准 evidence 列表里判 0。",
		"如果标准答案、问题主体和证据 speaker 存在冲突，以证据原文的核心事件为准；候选回答抓住证据原文的核心事件时仍判 score=1，不能因为候选回答纠正了 speaker 或主体归因就判 0，并在 reason 中写明 gold_conflict。",
		"按问题真正询问的维度判分：when/多久/日期问题重点判断时间是否正确，where 问题重点判断地点，what 问题重点判断事项；候选回答中的非核心补充描述即使与部分证据措辞不同，只要不改变被问维度且核心答案正确，不应判 0。",
		"如果问题是 what type/what kind/什么类型这类类型题，即使问题文本带日期，只要候选回答给出标准答案或证据支持的核心类型，并把日期不一致作为 gold_conflict/不确定说明，仍应判 score=1；不要因为候选指出数据集日期冲突就判 0。",
		"当问题是 when/多久/日期时，只要候选回答给出的时间与标准答案或证据原文一致，事件名、图片描述、形容词或旁支细节的差异不能作为判 0 的理由，除非这些差异会改变时间答案本身。",
		"",
		"问题：" + question.Question,
		"标准答案：" + question.Answer,
		"问题类型：" + question.CategoryLabel,
		"标准证据原文：\n" + renderLoCoMoEvidenceTexts(question.Evidence, evidenceTexts),
		"候选引用证据原文：\n" + renderLoCoMoCandidateEvidenceTexts(recall, evidenceTexts),
		"候选回答：\n" + recall,
	}, "\n")
}

func renderLoCoMoCandidateEvidenceTexts(recall string, evidenceTexts map[string]string) string {
	refs := extractLoCoMoRawRefs(recall)
	if len(refs) == 0 {
		return "无"
	}
	return renderLoCoMoEvidenceTexts(refs, evidenceTexts)
}

func extractLoCoMoRawRefs(text string) []string {
	matches := regexp.MustCompile(`\[\[raw:([^\]]+)\]\]`).FindAllStringSubmatch(text, -1)
	refs := make([]string, 0, len(matches))
	seen := map[string]bool{}
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		ref := strings.TrimSpace(match[1])
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	return refs
}

func renderLoCoMoEvidenceTexts(evidence []string, evidenceTexts map[string]string) string {
	if len(evidence) == 0 {
		return "无"
	}
	lines := make([]string, 0, len(evidence))
	for _, id := range evidence {
		text := strings.TrimSpace(evidenceTexts[id])
		if text == "" {
			text = "未提供"
		}
		lines = append(lines, "- "+id+"："+text)
	}
	return strings.Join(lines, "\n")
}

func completeLoCoMoText(ctx context.Context, client llm.Client, model string, messages []domain.Message) (string, error) {
	stream, err := client.Stream(ctx, llm.Request{Model: model, Messages: messages})
	if err != nil {
		return "", err
	}
	defer stream.Close()
	var builder strings.Builder
	for {
		chunk, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", err
		}
		if chunk.Type == llm.ChunkText {
			builder.WriteString(chunk.Text)
		}
		if chunk.Type == llm.ChunkDone {
			break
		}
	}
	return strings.TrimSpace(builder.String()), nil
}

func parseLoCoMoJudgeJSON(text string) (int, string) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		text = text[start : end+1]
	}
	var payload struct {
		Score  int    `json:"score"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(text), &payload); err == nil {
		if payload.Score != 1 {
			payload.Score = 0
		}
		return payload.Score, strings.TrimSpace(payload.Reason)
	}
	if strings.Contains(text, `"score":1`) || strings.Contains(text, "score:1") {
		return 1, strings.TrimSpace(text)
	}
	return 0, strings.TrimSpace(text)
}

type loCoMoDatasetLoadResult struct {
	Dataset loCoMoDataset
	Source  string
	SHA256  string
}

func loadLoCoMoDataset(ctx context.Context, path string) (loCoMoDataset, error) {
	result, err := loadLoCoMoDatasetWithMetadata(ctx, path)
	return result.Dataset, err
}

func loadLoCoMoDatasetWithMetadata(ctx context.Context, path string) (loCoMoDatasetLoadResult, error) {
	var data []byte
	var err error
	source := loCoMoDatasetSource(path)
	if strings.TrimSpace(path) != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = downloadLoCoMoDataset(ctx)
	}
	if err != nil {
		return loCoMoDatasetLoadResult{}, err
	}
	dataset, err := parseLoCoMoDataset(data)
	if err != nil {
		return loCoMoDatasetLoadResult{}, err
	}
	return loCoMoDatasetLoadResult{
		Dataset: dataset,
		Source:  source,
		SHA256:  loCoMoDatasetSHA256(data),
	}, nil
}

func loCoMoDatasetSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func loCoMoDatasetSource(path string) string {
	if strings.TrimSpace(path) != "" {
		return strings.TrimSpace(path)
	}
	return loCoMoDatasetURL
}

func downloadLoCoMoDataset(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loCoMoDatasetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download locomo dataset failed: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func renderLoCoMoEvalReport(summary loCoMoEvalSummary) string {
	accuracy := loCoMoEvalAccuracyForSummary(summary)
	metrics := loCoMoEvalMetricsForSummary(summary)
	byCategory := map[string]*memoryRuntimeRatioCounter{}
	for _, result := range summary.Results {
		category := firstNonEmpty(result.Question.CategoryLabel, "unknown")
		counter := byCategory[category]
		if counter == nil {
			counter = &memoryRuntimeRatioCounter{}
			byCategory[category] = counter
		}
		counter.add(result.JudgeScore == 1)
	}
	var builder strings.Builder
	builder.WriteString("# LoCoMo 长期记忆评测报告\n\n")
	builder.WriteString("## 总览\n\n")
	if !summary.StartedAt.IsZero() {
		builder.WriteString("- 开始时间：" + summary.StartedAt.Format(time.RFC3339) + "\n")
	}
	if !summary.FinishedAt.IsZero() {
		builder.WriteString("- 结束时间：" + summary.FinishedAt.Format(time.RFC3339) + "\n")
	}
	if strings.TrimSpace(summary.RunID) != "" {
		builder.WriteString("- run_id：" + summary.RunID + "\n")
	}
	if strings.TrimSpace(summary.GitCommit) != "" {
		builder.WriteString("- git_commit：" + summary.GitCommit + "\n")
	}
	if strings.TrimSpace(summary.DatasetSource) != "" {
		builder.WriteString("- dataset_source：" + summary.DatasetSource + "\n")
	}
	if strings.TrimSpace(summary.DatasetSHA256) != "" {
		builder.WriteString("- dataset_sha256：" + summary.DatasetSHA256 + "\n")
	}
	builder.WriteString("- 模型：" + firstNonEmpty(summary.Model, "未指定") + "\n")
	if len(summary.SampleIDs) > 0 {
		builder.WriteString("- sample_ids：" + strings.Join(summary.SampleIDs, ", ") + "\n")
	}
	if strings.TrimSpace(summary.QuestionRegex) != "" {
		builder.WriteString("- question_regex：" + summary.QuestionRegex + "\n")
	}
	builder.WriteString("- sample_offset：" + fmt.Sprint(summary.SampleOffset) + "\n")
	builder.WriteString("- sample_limit：" + fmt.Sprint(summary.SampleLimit) + "\n")
	builder.WriteString("- qa_offset：" + fmt.Sprint(summary.QAOffset) + "\n")
	builder.WriteString("- qa_limit：" + fmt.Sprint(summary.QALimit) + "\n")
	builder.WriteString("- message_limit：" + fmt.Sprint(summary.MessageLimit) + "\n")
	builder.WriteString("- min_accuracy_percent：" + formatLoCoMoFloat(summary.MinAccuracy) + "\n")
	builder.WriteString("- min_category_accuracy_percent：" + formatLoCoMoFloat(summary.MinCategoryAccuracy) + "\n")
	builder.WriteString("- 总体准确率：" + formatLoCoMoRatio(accuracy.Passed, accuracy.Total) + "\n")
	builder.WriteString("- 运行错误：" + fmt.Sprint(metrics.errors) + "\n")
	builder.WriteString("- 平均 organize：" + metrics.averageOrganize.String() + "\n")
	builder.WriteString("- 平均 recall：" + fmt.Sprint(metrics.averageRecallMS) + "ms\n")
	builder.WriteString("- 平均 judge：" + fmt.Sprint(metrics.averageJudgeMS) + "ms\n")
	builder.WriteString("- 平均总耗时：" + metrics.averageTotal.String() + "\n")
	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for _, category := range categories {
		counter := byCategory[category]
		builder.WriteString("- " + category + "：" + formatLoCoMoRatio(counter.pass, counter.total) + "\n")
	}
	if len(summary.Notes) > 0 {
		builder.WriteString("- 备注：" + strings.Join(summary.Notes, "；") + "\n")
	}
	builder.WriteString("\n## QA 明细\n\n")
	for index, result := range summary.Results {
		builder.WriteString("### " + fmt.Sprintf("%02d", index+1) + " " + result.Question.Question + "\n\n")
		builder.WriteString("- 样本：" + result.SampleID + "\n")
		builder.WriteString("- 类型：" + result.Question.CategoryLabel + "\n")
		builder.WriteString("- 标准答案：" + result.Question.Answer + "\n")
		builder.WriteString("- 证据：" + strings.Join(result.Question.Evidence, ", ") + "\n")
		if strings.TrimSpace(result.EvidenceText) != "" {
			builder.WriteString("- 证据原文：\n")
			for _, line := range strings.Split(result.EvidenceText, "\n") {
				if strings.TrimSpace(line) != "" {
					builder.WriteString("  " + line + "\n")
				}
			}
		}
		if strings.TrimSpace(result.CandidateEvidenceText) != "" && strings.TrimSpace(result.CandidateEvidenceText) != "无" {
			builder.WriteString("- 候选引用证据原文：\n")
			for _, line := range strings.Split(result.CandidateEvidenceText, "\n") {
				if strings.TrimSpace(line) != "" {
					builder.WriteString("  " + line + "\n")
				}
			}
		}
		builder.WriteString("- judge：" + fmt.Sprint(result.JudgeScore) + "\n")
		if strings.TrimSpace(result.JudgeReason) != "" {
			builder.WriteString("- 理由：" + result.JudgeReason + "\n")
		}
		if result.Error != "" {
			builder.WriteString("- 错误：" + result.Error + "\n")
		}
		builder.WriteString("- 耗时：organize " + result.OrganizeDuration.String() + " / recall " + fmt.Sprint(result.RecallDurationMS) + "ms / judge " + fmt.Sprint(result.JudgeDurationMS) + "ms\n")
		if strings.TrimSpace(result.Recall) != "" {
			builder.WriteString("\n```markdown\n")
			builder.WriteString(memoryRuntimeLiveEvalReportSnippet(result.Recall, 1600))
			builder.WriteString("\n```\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func renderLoCoMoStandardQAReport(summary loCoMoStandardQASummary) string {
	metrics := loCoMoStandardQAMetricsForSummary(summary)
	byCategory := map[string]*loCoMoStandardQAMetrics{}
	for _, result := range summary.Results {
		category := firstNonEmpty(result.Question.CategoryLabel, "unknown")
		counter := byCategory[category]
		if counter == nil {
			counter = &loCoMoStandardQAMetrics{}
			byCategory[category] = counter
		}
		counter.Total++
		if strings.TrimSpace(result.Error) != "" {
			counter.Errors++
		}
		if result.ExactMatch {
			counter.ExactMatches++
		}
		counter.F1Sum += result.F1
		counter.AverageOrganize += result.OrganizeDuration
		counter.AverageRecallMS += result.RecallDurationMS
	}
	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	var builder strings.Builder
	builder.WriteString("# LoCoMo Standard QA 评测报告\n\n")
	builder.WriteString("## 总览\n\n")
	if !summary.StartedAt.IsZero() {
		builder.WriteString("- 开始时间：" + summary.StartedAt.Format(time.RFC3339) + "\n")
	}
	if !summary.FinishedAt.IsZero() {
		builder.WriteString("- 结束时间：" + summary.FinishedAt.Format(time.RFC3339) + "\n")
	}
	if strings.TrimSpace(summary.RunID) != "" {
		builder.WriteString("- run_id：" + summary.RunID + "\n")
	}
	if strings.TrimSpace(summary.GitCommit) != "" {
		builder.WriteString("- git_commit：" + summary.GitCommit + "\n")
	}
	if strings.TrimSpace(summary.DatasetSource) != "" {
		builder.WriteString("- dataset_source：" + summary.DatasetSource + "\n")
	}
	if strings.TrimSpace(summary.DatasetSHA256) != "" {
		builder.WriteString("- dataset_sha256：" + summary.DatasetSHA256 + "\n")
	}
	builder.WriteString("- 协议：LoCoMo-QA answer prediction，主指标为官方 F1；exact match 仅作辅助；不使用 LLM judge。\n")
	builder.WriteString("- 模型：" + firstNonEmpty(summary.Model, "未指定") + "\n")
	if len(summary.SampleIDs) > 0 {
		builder.WriteString("- sample_ids：" + strings.Join(summary.SampleIDs, ", ") + "\n")
	}
	if strings.TrimSpace(summary.QuestionRegex) != "" {
		builder.WriteString("- question_regex：" + summary.QuestionRegex + "\n")
	}
	builder.WriteString("- sample_offset：" + fmt.Sprint(summary.SampleOffset) + "\n")
	builder.WriteString("- sample_limit：" + fmt.Sprint(summary.SampleLimit) + "\n")
	builder.WriteString("- qa_offset：" + fmt.Sprint(summary.QAOffset) + "\n")
	builder.WriteString("- qa_limit：" + fmt.Sprint(summary.QALimit) + "\n")
	builder.WriteString("- message_limit：" + fmt.Sprint(summary.MessageLimit) + "\n")
	builder.WriteString("- min_f1_percent：" + formatLoCoMoFloat(summary.MinF1) + "\n")
	builder.WriteString("- min_em_percent：" + formatLoCoMoFloat(summary.MinEM) + "\n")
	builder.WriteString("- exact_match：" + formatLoCoMoRatio(metrics.ExactMatches, metrics.Total) + "\n")
	builder.WriteString("- official_f1：" + fmt.Sprintf("%.2f%%", metrics.F1Percent()) + "\n")
	builder.WriteString("- 运行错误：" + fmt.Sprint(metrics.Errors) + "\n")
	builder.WriteString("- 平均 organize：" + metrics.AverageOrganize.String() + "\n")
	builder.WriteString("- 平均 recall：" + fmt.Sprint(metrics.AverageRecallMS) + "ms\n")
	for _, category := range categories {
		counter := byCategory[category]
		averageOrganize := time.Duration(0)
		averageRecall := int64(0)
		if counter.Total > 0 {
			averageOrganize = counter.AverageOrganize / time.Duration(counter.Total)
			averageRecall = counter.AverageRecallMS / int64(counter.Total)
		}
		builder.WriteString(fmt.Sprintf("- %s：EM %s / F1 %.2f%% / recall %dms / organize %s\n", category, formatLoCoMoRatio(counter.ExactMatches, counter.Total), counter.F1Percent(), averageRecall, averageOrganize))
	}
	if len(summary.Notes) > 0 {
		builder.WriteString("- 备注：" + strings.Join(summary.Notes, "；") + "\n")
	}
	builder.WriteString("\n## QA 明细\n\n")
	for index, result := range summary.Results {
		builder.WriteString("### " + fmt.Sprintf("%02d", index+1) + " " + result.Question.Question + "\n\n")
		builder.WriteString("- 样本：" + result.SampleID + "\n")
		builder.WriteString("- 类型：" + result.Question.CategoryLabel + "\n")
		builder.WriteString("- 标准答案：" + result.Question.Answer + "\n")
		builder.WriteString("- 预测答案：" + firstNonEmpty(result.Prediction, "空") + "\n")
		builder.WriteString("- exact_match：" + fmt.Sprint(result.ExactMatch) + "\n")
		builder.WriteString("- official_f1：" + fmt.Sprintf("%.4f", result.F1) + "\n")
		builder.WriteString("- 证据：" + strings.Join(result.Question.Evidence, ", ") + "\n")
		if strings.TrimSpace(result.EvidenceText) != "" {
			builder.WriteString("- 证据原文：\n")
			for _, line := range strings.Split(result.EvidenceText, "\n") {
				if strings.TrimSpace(line) != "" {
					builder.WriteString("  " + line + "\n")
				}
			}
		}
		if result.Error != "" {
			builder.WriteString("- 错误：" + result.Error + "\n")
		}
		builder.WriteString("- 耗时：organize " + result.OrganizeDuration.String() + " / recall " + fmt.Sprint(result.RecallDurationMS) + "ms\n")
		if strings.TrimSpace(result.Recall) != "" {
			builder.WriteString("\n```markdown\n")
			builder.WriteString(memoryRuntimeLiveEvalReportSnippet(result.Recall, 1200))
			builder.WriteString("\n```\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

type loCoMoEvalMetrics struct {
	errors          int
	averageOrganize time.Duration
	averageRecallMS int64
	averageJudgeMS  int64
	averageTotal    time.Duration
}

func loCoMoEvalMetricsForSummary(summary loCoMoEvalSummary) loCoMoEvalMetrics {
	count := len(summary.Results)
	if count == 0 {
		return loCoMoEvalMetrics{}
	}
	var organizeTotal time.Duration
	var recallTotal int64
	var judgeTotal int64
	var totalDuration time.Duration
	metrics := loCoMoEvalMetrics{}
	for _, result := range summary.Results {
		if strings.TrimSpace(result.Error) != "" {
			metrics.errors++
		}
		organizeTotal += result.OrganizeDuration
		recallTotal += result.RecallDurationMS
		judgeTotal += result.JudgeDurationMS
		totalDuration += result.OrganizeDuration + time.Duration(result.RecallDurationMS)*time.Millisecond + time.Duration(result.JudgeDurationMS)*time.Millisecond
	}
	metrics.averageOrganize = organizeTotal / time.Duration(count)
	metrics.averageRecallMS = recallTotal / int64(count)
	metrics.averageJudgeMS = judgeTotal / int64(count)
	metrics.averageTotal = totalDuration / time.Duration(count)
	return metrics
}

func formatLoCoMoRatio(pass int, total int) string {
	if total <= 0 {
		return "0/0 0.00%"
	}
	return fmt.Sprintf("%d/%d %.2f%%", pass, total, float64(pass)*100/float64(total))
}

func formatLoCoMoFloat(value float64) string {
	if value == float64(int64(value)) {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.2f", value)
}

func writeLoCoMoEvalReport(path string, report string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	path = memoryRuntimeLiveEvalReportPath(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, bytes.TrimSpace([]byte(report)), 0o644)
}

func (w *loCoMoStandardQAProgressWriter) Flush(summary loCoMoStandardQASummary) error {
	if w == nil {
		return nil
	}
	progress := summary
	progress.FinishedAt = time.Now()
	if err := writeLoCoMoEvalReport(w.options.ReportPath, renderLoCoMoStandardQAReport(progress)); err != nil {
		return err
	}
	if strings.TrimSpace(w.options.ResultsJSONLPath) == "" || w.written >= len(progress.Results) {
		return nil
	}
	if err := appendLoCoMoStandardQAJSONL(w.options.ResultsJSONLPath, progress, progress.Results[w.written:]); err != nil {
		return err
	}
	w.written = len(progress.Results)
	return nil
}

func writeLoCoMoStandardQAProgressReport(path string, summary loCoMoStandardQASummary) error {
	writer := &loCoMoStandardQAProgressWriter{options: loCoMoStandardQAProgressOptions{ReportPath: path}}
	return writer.Flush(summary)
}

func appendLoCoMoStandardQAJSONL(path string, summary loCoMoStandardQASummary, results []loCoMoStandardQAResult) error {
	if strings.TrimSpace(path) == "" || len(results) == 0 {
		return nil
	}
	path = memoryRuntimeLiveEvalReportPath(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	finishedAt := summary.FinishedAt
	if finishedAt.IsZero() {
		finishedAt = time.Now()
	}
	for _, result := range results {
		row := loCoMoStandardQAJSONLResult{
			RunID:              summary.RunID,
			GitCommit:          summary.GitCommit,
			DatasetSource:      summary.DatasetSource,
			DatasetSHA256:      summary.DatasetSHA256,
			Model:              summary.Model,
			SampleID:           result.SampleID,
			Question:           result.Question.Question,
			Answer:             result.Question.Answer,
			Prediction:         result.Prediction,
			ExactMatch:         result.ExactMatch,
			OfficialF1:         result.F1,
			TokenF1:            result.F1,
			Category:           result.Question.Category,
			CategoryLabel:      result.Question.CategoryLabel,
			Evidence:           append([]string(nil), result.Question.Evidence...),
			Error:              result.Error,
			OrganizeDurationMS: result.OrganizeDuration.Milliseconds(),
			RecallDurationMS:   result.RecallDurationMS,
			FinishedAt:         finishedAt.Format(time.RFC3339),
		}
		if err := encoder.Encode(row); err != nil {
			return err
		}
	}
	return nil
}
