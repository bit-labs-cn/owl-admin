Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[Windows.Forms.Application]::EnableVisualStyles()
$box = [Windows.Forms.Form]::new()
$box.Text = 'Owl Admin · 本机 API 回归'
$box.ClientSize = [Drawing.Size]::new(392,162)
$box.StartPosition = 'CenterScreen'
$box.TopMost = $true
$box.FormBorderStyle = 'FixedDialog'
$box.MaximizeBox = $false
$label = [Windows.Forms.Label]::new()
$label.SetBounds(22,18,350,26)
$label.Text = '请输入 6 位动态码以验证本机 API 测试账号'
$field = [Windows.Forms.TextBox]::new()
$field.SetBounds(22,52,348,34)
$field.Font = [Drawing.Font]::new('Segoe UI',16)
$field.MaxLength = 6
$field.UseSystemPasswordChar = $true
$ok = [Windows.Forms.Button]::new()
$ok.Text = '验证'
$ok.SetBounds(268,106,102,34)
$ok.Enabled = $false
$field.add_TextChanged({ $ok.Enabled = $field.Text -match '^[0-9]{6}$' })
$ok.DialogResult = 'OK'
$box.Add_Shown({$box.Activate(); $field.Select()})
$box.AcceptButton = $ok
$box.Controls.AddRange(@($field,$label,$ok))
try {
  if ($box.ShowDialog() -eq 'OK') { [Console]::Out.Write($field.Text) }
} finally { $box.Dispose() }
