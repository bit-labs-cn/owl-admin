from io import BytesIO
import json
import sys
from openpyxl import load_workbook

data = json.loads(sys.stdin.buffer.readline())
book = load_workbook(BytesIO(sys.stdin.buffer.read()))
sheet = book["用户"]
assert [cell.value for cell in sheet[1][:3]] == ["用户账号", "用户昵称", "初始密码"]
sheet.delete_rows(2, sheet.max_row)
sheet.append([data["name"], "回归", data["password"]])
sheet.append([data["bad"], "错误", "abc"])
out = BytesIO()
book.save(out)
sys.stdout.buffer.write(out.getvalue())
