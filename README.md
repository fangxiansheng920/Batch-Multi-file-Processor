常用命令示例

bash

\# 处理当前目录下所有 .log 文件，输出到 ./out

./batch-processor process \*.log -o ./out



\# 递归处理 ./data 目录下的 .json 和 .csv 文件，并发数 8

./batch-processor process ./data -r -c 8 --ext .json,.csv -o ./processed



\# 试运行：只显示会处理哪些文件（不执行写入）

./batch-processor process ./data --dry-run



\# 仅处理文件名匹配正则 access\_2024.\*\\.log 的文件

./batch-processor process ./logs -r --regex "^access\_2024.\*\\.log$"



\# 覆盖已存在的输出文件

./batch-processor process \*.txt -o ./out --overwrite



\# 详细模式查看实时日志

./batch-processor process ./data -v -c 2

