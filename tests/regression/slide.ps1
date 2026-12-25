Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[Windows.Forms.Application]::EnableVisualStyles()
$challenge = [Console]::ReadLine() | ConvertFrom-Json
function Read-PuzzleImage([string]$encoded) {
    $stream = [IO.MemoryStream]::new([Convert]::FromBase64String(($encoded -split ',')[-1]))
    return [Drawing.Image]::FromStream($stream)
}
$form = [Windows.Forms.Form]::new()
$form.Text = 'Owl Admin API | 请拖动滑条对齐拼图'
$form.StartPosition = 'CenterScreen'
$form.TopMost = $true
$board = [Windows.Forms.PictureBox]::new()
$board.Image = Read-PuzzleImage $challenge.masterImage
$board.Size = $board.Image.Size
$piece = [Windows.Forms.PictureBox]::new()
$piece.Image = Read-PuzzleImage $challenge.tileImage
$piece.Size = $piece.Image.Size
$piece.Top = $challenge.tileY
$piece.BackColor = [Drawing.Color]::Transparent
$board.Controls.Add($piece)
$slider = [Windows.Forms.TrackBar]::new()
$slider.Top = $board.Height + 5
$slider.Width = $board.Width
$slider.Maximum = $board.Width - $piece.Width
$slider.TickStyle = 'None'
$slider.Add_ValueChanged({$piece.Left = $slider.Value})
$ok = [Windows.Forms.Button]::new()
$ok.Text = '确认'
$ok.Top = $slider.Bottom
$ok.Width = $board.Width
$ok.Height = 35
$ok.DialogResult = 'OK'
$form.ClientSize = [Drawing.Size]::new($board.Width,$ok.Bottom)
$form.Controls.AddRange(@($board,$slider,$ok))
if ($form.ShowDialog() -ne 'OK') { exit 1 }
[Console]::WriteLine($slider.Value)
$form.Dispose()
