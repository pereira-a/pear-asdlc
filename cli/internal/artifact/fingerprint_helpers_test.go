package artifact_test

import "os"

func writeTestFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func readTestFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
