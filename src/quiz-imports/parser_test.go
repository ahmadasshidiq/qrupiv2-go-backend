package quizimports

import "testing"

func textLines(values ...string) []contentLine {
	lines := make([]contentLine, 0, len(values))
	for _, value := range values {
		if len(value) > 4 && value[:4] == "IMG:" {
			lines = append(lines, contentLine{ImagePath: value[4:]})
			continue
		}
		lines = append(lines, contentLine{Text: value})
	}
	return lines
}

func TestParseQuestions(t *testing.T) {
	lines := textLines(
		"ULANGAN HARIAN MATEMATIKA",
		"Nama: ____________ Kelas: ____",
		"I. Pilihan Ganda",
		"1. Hasil dari 2 + 2 adalah",
		"A. 3",
		"B. 4",
		"C. 5",
		"2. Perhatikan gambar berikut! (5 poin)",
		"IMG:/tmp/figure-1.png",
		"Bangun di atas disebut",
		"a. segitiga b. persegi c. lingkaran d. trapesium",
		"Jawaban: B",
		"3. Ibu kota Indonesia adalah",
		"A. Jakarta B. Bandung",
		"C. Surabaya",
		"II. Benar atau Salah",
		"1. Matahari terbit dari timur.",
		"2. Air membeku pada suhu 50 derajat.",
		"III. Isian Singkat",
		"1. 5 x 5 = ....",
		"IV. Uraian",
		"1. Jelaskan proses fotosintesis!",
		"tuliskan dengan lengkap.",
		"- 2 -",
		"Kunci Jawaban",
		"1. B 3. A",
	)

	questions, warnings, images := parseQuestions(lines, 2)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(questions) != 7 {
		t.Fatalf("expected 7 questions, got %d: %+v", len(questions), questions)
	}

	q1 := questions[0]
	if q1.Type != typeMultipleChoice || len(q1.Options) != 3 || q1.Options[1].Label != "4" || q1.CorrectAnswer != "B" || q1.Points != 2 {
		t.Fatalf("question 1 mismatch: %+v", q1)
	}
	q2 := questions[1]
	if q2.Points != 5 || len(q2.Options) != 4 || q2.Options[3].Label != "trapesium" || q2.CorrectAnswer != "B" || q2.QuestionText != "Perhatikan gambar berikut!\nBangun di atas disebut" {
		t.Fatalf("question 2 mismatch: %+v", q2)
	}
	if images[1] != "/tmp/figure-1.png" {
		t.Fatalf("question 2 image not attached: %v", images)
	}
	q3 := questions[2]
	if len(q3.Options) != 3 || q3.Options[2].Label != "Surabaya" || q3.CorrectAnswer != "A" {
		t.Fatalf("question 3 mismatch: %+v", q3)
	}
	if questions[3].Type != typeTrueFalse || questions[3].CorrectAnswer != "" || questions[4].Type != typeTrueFalse {
		t.Fatalf("true/false mismatch: %+v %+v", questions[3], questions[4])
	}
	if questions[5].Type != typeFillBlank || len(questions[5].Options) != 0 {
		t.Fatalf("fill blank mismatch: %+v", questions[5])
	}
	essay := questions[6]
	if essay.Type != typeEssay || essay.QuestionText != "Jelaskan proses fotosintesis!\ntuliskan dengan lengkap." {
		t.Fatalf("essay mismatch: %+v", essay)
	}
}

func TestUnknownAnswerStaysEmpty(t *testing.T) {
	questions, _, _ := parseQuestions(textLines("1. Pilih satu", "A. x", "B. y", "Jawaban: Z"), 1)
	if len(questions) != 1 || questions[0].CorrectAnswer != "" {
		t.Fatalf("expected empty answer, got %+v", questions)
	}
}
