// Command pdf downloads the portal-rendered HTML for a document and converts
// it to PDF using a locally installed Chrome or Chromium. It is an optional
// example adapter: the fatura library itself stays dependency-free and does
// not bundle an HTML-to-PDF engine.
//
// Run it with portal credentials and a document ETTN:
//
//	FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
//	  go run ./examples/pdf -ettn <ettn> -status Onaylanmadı -out invoice.pdf
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura"
)

func main() {
	ettn := flag.String("ettn", "", "document ETTN to render")
	status := flag.String("status", fatura.ApprovalNotApproved, "onayDurumu (Onaylandı or Onaylanmadı)")
	out := flag.String("out", "", "output PDF path (default: <ettn>.pdf)")
	chromePath := flag.String("chrome", os.Getenv("CHROME_PATH"), "path to Chrome/Chromium (default: auto-detect)")
	flag.Parse()

	if strings.TrimSpace(*ettn) == "" {
		log.Fatal("missing -ettn")
	}
	user, pass := os.Getenv("FATURA_USER"), os.Getenv("FATURA_PASS")
	if user == "" || pass == "" {
		log.Fatal("set FATURA_USER and FATURA_PASS environment variables")
	}
	var client *fatura.Client
	if os.Getenv("FATURA_ENV") == "test" {
		client = fatura.NewTestClient(fatura.WithTimeout(45 * time.Second))
	} else {
		client = fatura.NewClient(fatura.WithTimeout(45 * time.Second))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.Login(ctx, user, pass); err != nil {
		log.Fatalf("login: %v", err)
	}
	defer func() { _ = client.Logout(context.Background()) }()

	html, err := client.GetDocumentHTML(ctx, strings.TrimSpace(*ettn), *status)
	if err != nil {
		log.Fatalf("download HTML: %v", err)
	}
	browser := *chromePath
	if browser == "" {
		browser = findBrowser()
	}
	if browser == "" {
		log.Fatal("Chrome/Chromium not found; set CHROME_PATH or pass -chrome")
	}

	htmlFile, err := os.CreateTemp("", "fatura-*.html")
	if err != nil {
		log.Fatalf("create temporary HTML: %v", err)
	}
	htmlPath := htmlFile.Name()
	defer os.Remove(htmlPath)
	if _, err := htmlFile.WriteString(html); err != nil {
		htmlFile.Close()
		log.Fatalf("write temporary HTML: %v", err)
	}
	if err := htmlFile.Close(); err != nil {
		log.Fatalf("close temporary HTML: %v", err)
	}

	outPath := strings.TrimSpace(*out)
	if outPath == "" {
		outPath = filepath.Base(strings.TrimSpace(*ettn)) + ".pdf"
	}
	absOut, err := filepath.Abs(outPath)
	if err != nil {
		log.Fatalf("resolve output path: %v", err)
	}
	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--print-to-pdf=" + absOut,
		"file://" + filepath.ToSlash(htmlPath),
	}
	cmd := exec.CommandContext(ctx, browser, args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		log.Fatalf("browser PDF conversion failed: %v\n%s", err, strings.TrimSpace(string(output)))
	}
	if _, err := os.Stat(absOut); err != nil {
		log.Fatalf("PDF was not created at %s: %v", absOut, err)
	}
	fmt.Printf("PDF saved to %s\n", absOut)
}

func findBrowser() string {
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}
