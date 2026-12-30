//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const saveExportPowerShell = `[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$d = New-Object System.Windows.Forms.SaveFileDialog
$d.Title = 'PDF speichern oder teilen'
$d.Filter = 'PDF-Dokumente (*.pdf)|*.pdf'
switch ([IO.Path]::GetExtension($env:FFW_EXPORT_NAME)) {
  '.pem' { $d.Title = 'Signaturzertifikat speichern'; $d.Filter = 'Signaturzertifikate (*.pem)|*.pem' }
  '.p12' { $d.Title = 'Signatur-Backup speichern'; $d.Filter = 'Signatur-Backups (*.p12)|*.p12' }
}
$d.FileName = $env:FFW_EXPORT_NAME
if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Write($d.FileName) }
`

func Share(path string) (bool, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", saveExportPowerShell)
	cmd.Env = append(os.Environ(), "FFW_EXPORT_NAME="+filepath.Base(path))
	output, err := cmd.Output()
	if err != nil {
		return true, err
	}
	destination := strings.TrimSpace(string(output))
	if destination == "" || filepath.Clean(destination) == filepath.Clean(path) {
		return true, nil
	}
	return true, copyExport(path, destination)
}
