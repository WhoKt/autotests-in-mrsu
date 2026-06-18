package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

const (
	DEEPSEEK_API_KEY = ""

	DEEPSEEK_URL  = "https://openrouter.ai/api/v1/chat/completions"
	POLL_INTERVAL = 1500 * time.Millisecond

	TEST_LOCAL_FILE = false
	SITE_URL        = "https://p.mrsu.ru"
	LOCAL_HTML      = "C:/autoTests/index.html"
)

// -------- DeepSeek --------
func askDeepseek(question string, answers []string) []string {
	prompt := "Верни ТОЛЬКО строки с ответами.\n" +
		"Строго формат:\n" +
		"Ответ: <точный текст варианта>\n" +
		"Если правильных ответов несколько — верни несколько строк.\n" +
		"Не добавляй ничего лишнего.\n\n" +
		"Вопрос: " + question + "\n" +
		"Варианты: " + strings.Join(answers, " | ")

	payload := map[string]interface{}{
		"model": "deepseek/deepseek-chat",
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0,
	}

	body, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", DEEPSEEK_URL, bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+DEEPSEEK_API_KEY)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "http://localhost")
	req.Header.Set("X-Title", "deepseek-helper")

	client := &http.Client{Timeout: 30 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		log.Println("Ошибка API:", err)
		return nil
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var data map[string]interface{}
	json.Unmarshal(respBody, &data)

	choices := data["choices"].([]interface{})
	msg := choices[0].(map[string]interface{})["message"].(map[string]interface{})
	text := msg["content"].(string)

	log.Println("Ответ модели:", text)

	re := regexp.MustCompile(`Ответ:\s*(.+)`)
	matches := re.FindAllStringSubmatch(text, -1)

	var result []string
	seen := make(map[string]bool)

	for _, m := range matches {
		if len(m) < 2 {
			continue
		}

		line := strings.TrimSpace(m[1])

		for _, opt := range answers {
			opt = strings.TrimSpace(opt)

			if strings.Contains(strings.ToLower(line), strings.ToLower(opt)) {
				if !seen[opt] {
					result = append(result, opt)
					seen[opt] = true
				}
			}
		}
	}

	return result
}

// -------- подсветка + выбор --------
func highlightAnswers(ctx context.Context, answers []string) {
	jsArg, _ := json.Marshal(answers)

	js := `
	const answers = ` + string(jsArg) + `.map(a => a.trim());

	const items = document.querySelectorAll('.ptest-text');

	items.forEach(el => el.style.background = '');

	items.forEach(el => {
		const text = el.innerText.trim();

		if (!answers.includes(text)) return;

		el.style.background = '#c8f7c5';

		// ищем ближайший контейнер
		let container = el.closest('label, div, li');

		let input = null;

		if (container) {
			input = container.querySelector('input[type="radio"], input[type="checkbox"]');
		}

		// fallback: ищем глобально рядом
		if (!input) {
			const allInputs = document.querySelectorAll('input[type="radio"], input[type="checkbox"]');
			allInputs.forEach(inp => {
				const parent = inp.closest('label, div, li');
				if (parent && parent.innerText.includes(text)) {
					input = inp;
				}
			});
		}

		if (input) {
			// если уже выбран — пропускаем
			if (input.checked) return;

			// 1. нативный клик
			input.click();

			// 2. триггерим change (важно для React/Vue)
			input.dispatchEvent(new Event('change', { bubbles: true }));

			// 3. дополнительный click (на случай кастомных обработчиков)
			input.dispatchEvent(new Event('click', { bubbles: true }));

		} else {
			// fallback — клик по самому элементу
			el.click();
		}
	});
	`

	chromedp.Run(ctx, chromedp.Evaluate(js, nil))
}

// -------- парсинг --------
func getQuestionAndAnswers(ctx context.Context) (string, []string) {
	var question string
	var answers []string

	err := chromedp.Run(ctx,
		chromedp.Text(`[style*="margin-bottom: 20px"]`, &question, chromedp.ByQuery),
		chromedp.Evaluate(`Array.from(document.querySelectorAll('.ptest-text')).map(el => el.innerText)`, &answers),
	)

	if err != nil {
		log.Println("Ошибка парсинга:", err)
		return "", nil
	}

	for i := range answers {
		answers[i] = strings.TrimSpace(answers[i])
	}

	return strings.TrimSpace(question), answers
}

// -------- main --------
func main() {
	ctx, cancel := chromedp.NewExecAllocator(context.Background(),
		chromedp.ExecPath(`C:\Program Files\Google\Chrome\Application\chrome.exe`),
		chromedp.Flag("headless", false),
	)
	defer cancel()

	ctx, cancel = chromedp.NewContext(ctx)
	defer cancel()

	if TEST_LOCAL_FILE {
		log.Println("Открытие локального файла")
		chromedp.Run(ctx,
			chromedp.Navigate(LOCAL_HTML),
		)
	} else {
		log.Println("Открытие сайта")
		chromedp.Run(ctx,
			chromedp.Navigate(SITE_URL),
		)
		log.Println("Авторизуйтесь вручную")
	}

	var lastQuestion string

	for {
		var url string
		chromedp.Run(ctx, chromedp.Location(&url))

		if !TEST_LOCAL_FILE && !strings.HasPrefix(url, "https://p.mrsu.ru/Learning/Test/Run/Session") {
			log.Println("Не страница теста → ожидание")
			time.Sleep(POLL_INTERVAL)
			continue
		}

		question, answers := getQuestionAndAnswers(ctx)

		if question == "" || len(answers) == 0 {
			time.Sleep(POLL_INTERVAL)
			continue
		}

		if question == lastQuestion {
			time.Sleep(POLL_INTERVAL)
			continue
		}

		lastQuestion = question

		log.Println("Новый вопрос:")
		log.Println(question)

		answersFromAI := askDeepseek(question, answers)

		if len(answersFromAI) > 0 {
			highlightAnswers(ctx, answersFromAI)
			log.Println("Подсветка применена:", answersFromAI)
		}

		time.Sleep(POLL_INTERVAL)
	}
}
