package quizimports

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	typeMultipleChoice = "multiple_choice"
	typeTrueFalse      = "true_false"
	typeFillBlank      = "fill_blank"
	typeEssay          = "essay"
)

var (
	questionStartPattern = regexp.MustCompile(`^\s*(?:(?i:soal|no\.?)\s*)?(\d{1,3})\s*[.)\]]\s*(.*)$`)
	optionStartPattern   = regexp.MustCompile(`^\s*\(?([A-Ea-e])\s*[.)]\s*(.+)$`)
	inlineOptionPattern  = regexp.MustCompile(`(?:^|\s)\(?([A-Ea-e])[.)]\s+`)
	answerLinePattern    = regexp.MustCompile(`(?i)^\s*(?:kunci\s*jawaban|kunci|jawaban|jawab|answer)\s*[:=]\s*(.+)$`)
	answerKeyHeader      = regexp.MustCompile(`(?i)^\s*(?:[IVX]+\.\s*|[A-Z]\.\s*)?kunci\s*jawaban\s*:?\s*$`)
	answerKeyPairPattern = regexp.MustCompile(`(?i)(\d{1,3})\s*[.):=-]?\s*(benar|salah|true|false|[A-E]|[BS])\b`)
	pointsPattern        = regexp.MustCompile(`(?i)[(\[]\s*(?:(\d{1,3})\s*(?:poin|point|pts|skor|nilai)|(?:poin|point|skor|nilai|bobot)\s*[:=]?\s*(\d{1,3}))\s*[)\]]`)
	blankPattern         = regexp.MustCompile(`_{3,}|\.{3,}|…|=\s*$`)
	trueFalseHint        = regexp.MustCompile(`(?i)\(\s*B\s*/\s*S\s*\)|\bbenar\s+atau\s+salah\b|\btrue\s+or\s+false\b`)
	pageNumberPattern    = regexp.MustCompile(`^\s*(?:-\s*)?\d{1,3}(?:\s*-)?\s*$|(?i)^\s*halaman\s+\d+`)
	sectionPrefixPattern = regexp.MustCompile(`(?i)^\s*(?:(?:[IVX]+|[A-E])\s*[.)]\s*)?(?:bagian\s+\S+\s*[:.-]?\s*)?(?:soal\s+)?`)
	sectionPatterns      = []struct {
		pattern *regexp.Regexp
		qType   string
	}{
		{regexp.MustCompile(`(?i)^(?:pilihan\s*ganda|multiple\s*choice)`), typeMultipleChoice},
		{regexp.MustCompile(`(?i)^(?:benar\s*(?:atau|/|-)\s*salah|true\s*(?:or|/)\s*false)`), typeTrueFalse},
		{regexp.MustCompile(`(?i)^(?:isian(?:\s*singkat)?|isilah\s+titik|fill\s*in)`), typeFillBlank},
		{regexp.MustCompile(`(?i)^(?:essay|esai|uraian)\b`), typeEssay},
	}
)

type draftQuestion struct {
	number   int
	text     []string
	options  []ImportedOption
	answer   string
	points   int
	image    string
	typeHint string
}

type questionParser struct {
	questions     []*draftQuestion
	current       *draftQuestion
	sectionType   string
	pendingImage  string
	inAnswerKey   bool
	answerKey     map[int]string
	extraImages   int
	defaultPoints int
}

// parseQuestions turns ordered document lines into quiz questions. It is purely
// rule-based: answers are only filled when the document states them explicitly.
func parseQuestions(lines []contentLine, defaultPoints int) ([]ImportedQuestion, []string, map[int]string) {
	parser := &questionParser{answerKey: map[int]string{}, defaultPoints: defaultPoints}
	for _, line := range lines {
		if line.ImagePath != "" {
			parser.addImage(line.ImagePath)
			continue
		}
		parser.addText(normalizeSpaces(line.Text))
	}
	return parser.finish()
}

func (p *questionParser) addImage(path string) {
	if p.inAnswerKey {
		return
	}
	if p.current != nil && len(p.current.options) == 0 && p.current.image == "" {
		p.current.image = path
		return
	}
	if p.pendingImage != "" {
		p.extraImages++
	}
	p.pendingImage = path
}

func (p *questionParser) addText(text string) {
	if text == "" || pageNumberPattern.MatchString(text) {
		return
	}
	if answerKeyHeader.MatchString(text) {
		p.closeQuestion()
		p.inAnswerKey = true
		return
	}
	if p.inAnswerKey {
		for _, match := range answerKeyPairPattern.FindAllStringSubmatch(text, -1) {
			number, _ := strconv.Atoi(match[1])
			p.answerKey[number] = match[2]
		}
		return
	}
	if qType, ok := sectionType(text); ok {
		p.closeQuestion()
		p.sectionType = qType
		return
	}
	if match := questionStartPattern.FindStringSubmatch(text); match != nil && p.isNextNumber(match[1]) {
		number, _ := strconv.Atoi(match[1])
		p.closeQuestion()
		p.current = &draftQuestion{number: number, typeHint: p.sectionType, image: p.pendingImage}
		p.pendingImage = ""
		p.appendBody(match[2])
		return
	}
	if p.current == nil {
		return
	}
	p.appendBody(text)
}

func (p *questionParser) isNextNumber(raw string) bool {
	number, err := strconv.Atoi(raw)
	if err != nil || number == 0 {
		return false
	}
	if p.current == nil {
		if len(p.questions) == 0 {
			return true
		}
		last := p.questions[len(p.questions)-1].number
		return number == last+1 || number == 1
	}
	// Numbering restarts at 1 for each section (e.g. essay after multiple choice).
	return number == p.current.number+1 || (number == 1 && p.sectionType != "")
}

func (p *questionParser) appendBody(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	question := p.current
	if match := answerLinePattern.FindStringSubmatch(text); match != nil {
		question.answer = strings.TrimSpace(match[1])
		return
	}
	if match := pointsPattern.FindStringSubmatch(text); match != nil {
		question.points, _ = strconv.Atoi(firstNonEmpty(match[1], match[2]))
		text = strings.TrimSpace(pointsPattern.ReplaceAllString(text, ""))
		if text == "" {
			return
		}
	}

	expected := byte('A' + len(question.options))
	if options := splitInlineOptions(text, expected); len(options) > 0 {
		if len(question.options) == 0 && options[0].prefix != "" {
			question.text = append(question.text, options[0].prefix)
		}
		for _, option := range options {
			question.options = append(question.options, ImportedOption{Value: option.value, Label: option.label})
		}
		return
	}
	if match := optionStartPattern.FindStringSubmatch(text); match != nil && strings.ToUpper(match[1])[0] == expected {
		question.options = append(question.options, ImportedOption{Value: string(expected), Label: strings.TrimSpace(match[2])})
		return
	}
	if len(question.options) > 0 {
		last := &question.options[len(question.options)-1]
		last.Label = strings.TrimSpace(last.Label + " " + text)
		return
	}
	question.text = append(question.text, text)
}

type inlineOption struct {
	prefix string
	value  string
	label  string
}

// splitInlineOptions handles lines such as "A. 4   B. 6   C. 8" (two or more markers in
// alphabetical order). The first marker must be the next expected option letter.
func splitInlineOptions(text string, expected byte) []inlineOption {
	matches := inlineOptionPattern.FindAllStringSubmatchIndex(text, -1)
	var accepted [][]int
	next := expected
	for _, match := range matches {
		letter := strings.ToUpper(text[match[2]:match[3]])[0]
		if letter == next {
			accepted = append(accepted, match)
			next++
		}
	}
	if len(accepted) < 2 {
		return nil
	}
	options := make([]inlineOption, 0, len(accepted))
	prefix := strings.TrimSpace(text[:accepted[0][0]])
	for index, match := range accepted {
		end := len(text)
		if index+1 < len(accepted) {
			end = accepted[index+1][0]
		}
		options = append(options, inlineOption{
			value: strings.ToUpper(text[match[2]:match[3]]),
			label: strings.TrimSpace(text[match[1]:end]),
		})
	}
	options[0].prefix = prefix
	return options
}

func (p *questionParser) closeQuestion() {
	if p.current != nil {
		p.questions = append(p.questions, p.current)
		p.current = nil
	}
}

func (p *questionParser) finish() ([]ImportedQuestion, []string, map[int]string) {
	p.closeQuestion()
	var warnings []string
	if p.pendingImage != "" || p.extraImages > 0 {
		warnings = append(warnings, "Beberapa gambar tidak dapat dipasangkan ke soal mana pun, silakan cek kembali.")
	}

	usedImages := map[int]string{}
	keyApplied := map[int]bool{}
	result := make([]ImportedQuestion, 0, len(p.questions))
	for index, draft := range p.questions {
		// An answer key only lists numbers, so it is applied to the first question with that
		// number; later sections that restart numbering are left for the teacher to fill.
		keyAnswer := ""
		if !keyApplied[draft.number] {
			keyAnswer = p.answerKey[draft.number]
			keyApplied[draft.number] = true
		}
		question := p.build(draft, keyAnswer)
		if question.QuestionText == "" {
			warnings = append(warnings, fmt.Sprintf("Soal %d tidak memiliki teks pertanyaan.", index+1))
		}
		if draft.image != "" {
			usedImages[index] = draft.image
		}
		result = append(result, question)
	}
	return result, warnings, usedImages
}

func (p *questionParser) build(draft *draftQuestion, keyAnswer string) ImportedQuestion {
	text := strings.TrimSpace(strings.Join(draft.text, "\n"))
	points := draft.points
	if points <= 0 {
		points = p.defaultPoints
	}
	answer := draft.answer
	if answer == "" {
		answer = keyAnswer
	}

	options := draft.options
	qType := draft.typeHint
	switch {
	case isTrueFalseOptions(options) || (len(options) == 0 && (qType == typeTrueFalse || trueFalseHint.MatchString(text))):
		qType = typeTrueFalse
		options = []ImportedOption{{Label: "Benar", Value: "true"}, {Label: "Salah", Value: "false"}}
		answer = normalizeTrueFalse(answer)
	case len(options) >= 2:
		qType = typeMultipleChoice
		answer = normalizeChoice(answer, options)
	default:
		if len(options) == 1 {
			text = strings.TrimSpace(text + "\n" + options[0].Value + ". " + options[0].Label)
		}
		options = []ImportedOption{}
		if qType != typeEssay && (qType == typeFillBlank || blankPattern.MatchString(text)) {
			qType = typeFillBlank
		} else {
			qType = typeEssay
		}
	}

	return ImportedQuestion{QuestionText: text, Type: qType, Options: options, CorrectAnswer: answer, Points: points}
}

func sectionType(text string) (string, bool) {
	if len([]rune(text)) > 60 || questionStartPattern.MatchString(text) {
		return "", false
	}
	header := sectionPrefixPattern.ReplaceAllString(text, "")
	for _, section := range sectionPatterns {
		if section.pattern.MatchString(header) {
			return section.qType, true
		}
	}
	return "", false
}

func isTrueFalseOptions(options []ImportedOption) bool {
	if len(options) != 2 {
		return false
	}
	first := strings.ToLower(strings.TrimSpace(options[0].Label))
	second := strings.ToLower(strings.TrimSpace(options[1].Label))
	return (first == "benar" && second == "salah") || (first == "true" && second == "false")
}

func normalizeTrueFalse(answer string) string {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "benar", "b", "true", "t", "a":
		return "true"
	case "salah", "s", "false", "f":
		return "false"
	}
	return ""
}

func normalizeChoice(answer string, options []ImportedOption) string {
	answer = strings.ToUpper(strings.TrimSpace(answer))
	if answer == "" {
		return ""
	}
	answer = strings.TrimRight(answer[:1], ".)")
	for _, option := range options {
		if option.Value == answer {
			return answer
		}
	}
	return ""
}

func normalizeSpaces(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, " ", " ")), " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
