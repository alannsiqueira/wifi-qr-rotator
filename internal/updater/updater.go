package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Repo = "alannsiqueira/wifi-qr-rotator"

type ReleaseInfo struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url"`
	DownloadURL    string `json:"download_url"`
	ChecksumsURL   string `json:"checksums_url"`
	Notes          string `json:"notes"`
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func parseSemver(v string) [3]int {
	v = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(v), "v"))
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		if n, err := strconv.Atoi(parts[i]); err == nil {
			out[i] = n
		}
	}
	return out
}

// IsNewerVersion retorna true se latest for estritamente maior que current.
func IsNewerVersion(current, latest string) bool {
	if strings.TrimSpace(latest) == "" {
		return false
	}
	c := parseSemver(current)
	l := parseSemver(latest)
	for i := 0; i < 3; i++ {
		if l[i] > c[i] {
			return true
		}
		if l[i] < c[i] {
			return false
		}
	}
	// Se current for dev (ex: v1.0.0-dev) e latest for release estavel v1.0.0
	if strings.Contains(strings.ToLower(current), "-dev") && !strings.Contains(strings.ToLower(latest), "-dev") {
		return true
	}
	return false
}

func Check(currentVersion string) (*ReleaseInfo, error) {
	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "WifiQrRotator-Updater/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar GitHub Releases: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API retornou HTTP %d", resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("falha ao ler JSON do release: %w", err)
	}

	info := &ReleaseInfo{
		CurrentVersion: currentVersion,
		LatestVersion:  rel.TagName,
		HasUpdate:      IsNewerVersion(currentVersion, rel.TagName),
		ReleaseURL:     rel.HTMLURL,
		Notes:          strings.TrimSpace(rel.Body),
	}
	for _, a := range rel.Assets {
		switch a.Name {
		case "wifi-qr-rotator.exe":
			info.DownloadURL = a.BrowserDownloadURL
		case "SHA256SUMS.txt":
			info.ChecksumsURL = a.BrowserDownloadURL
		}
	}
	return info, nil
}

func fetchExpectedSHA256(client *http.Client, checksumsURL string) (string, error) {
	if checksumsURL == "" {
		return "", nil
	}
	resp, err := client.Get(checksumsURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("falha ao baixar SHA256SUMS.txt (HTTP %d)", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`([a-fA-F0-9]{64})\s+wifi-qr-rotator\.exe`)
	m := re.FindStringSubmatch(string(b))
	if len(m) < 2 {
		return "", fmt.Errorf("hash de wifi-qr-rotator.exe nao encontrado em SHA256SUMS.txt")
	}
	return strings.ToLower(m[1]), nil
}

// Apply baixa o novo executavel, valida SHA-256 e faz troca segura (hot-swap) no Windows.
func Apply(exePath, currentVersion string) (*ReleaseInfo, error) {
	info, err := Check(currentVersion)
	if err != nil {
		return nil, err
	}
	if !info.HasUpdate {
		return info, nil
	}
	if info.DownloadURL == "" {
		return nil, fmt.Errorf("asset wifi-qr-rotator.exe nao encontrado no release %s", info.LatestVersion)
	}

	client := &http.Client{Timeout: 60 * time.Second}
	expectedHash, err := fetchExpectedSHA256(client, info.ChecksumsURL)
	if err != nil {
		return nil, fmt.Errorf("erro ao verificar checksums: %w", err)
	}

	resp, err := client.Get(info.DownloadURL)
	if err != nil {
		return nil, fmt.Errorf("falha ao baixar %s: %w", info.LatestVersion, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download retornou HTTP %d", resp.StatusCode)
	}

	newPath := exePath + ".new"
	oldPath := exePath + ".old"
	_ = os.Remove(newPath)

	f, err := os.Create(newPath)
	if err != nil {
		return nil, fmt.Errorf("nao foi possivel criar arquivo temporario %s: %w", newPath, err)
	}

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		f.Close()
		_ = os.Remove(newPath)
		return nil, fmt.Errorf("erro durante o download: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(newPath)
		return nil, err
	}

	actualHash := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	if expectedHash != "" && actualHash != expectedHash {
		_ = os.Remove(newPath)
		return nil, fmt.Errorf("SHA-256 divergente (esperado=%s, obtido=%s)", expectedHash, actualHash)
	}

	// Hot-swap seguro no Windows: renomeia o .exe em execucao para .old e move o novo para o lugar
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return nil, fmt.Errorf("nao foi possivel renomear executavel atual: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		// Rollback
		_ = os.Rename(oldPath, exePath)
		return nil, fmt.Errorf("nao foi possivel instalar nova versao: %w", err)
	}

	return info, nil
}
