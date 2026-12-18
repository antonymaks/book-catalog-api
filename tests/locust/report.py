"""Summarize measured complete actions; keep unrounded samples in the CSV files."""
import csv
import json
import math
import statistics
import sys
from collections import defaultdict
from datetime import datetime, timedelta
from pathlib import Path

root = Path(sys.argv[1])
full = any(root.glob('r*-u*/run.json'))
rows = []
actions = []
operations = []
def stats(samples):
    times = sorted(float(x['elapsed_ms']) for x in samples)
    return [len(times), round(statistics.mean(times), 3), round(statistics.median(times), 3),
            round(times[math.ceil(.95*len(times))-1], 3), sum(bool(x['error']) for x in samples)]
starts, ends = [], []
for path in sorted(root.glob('r*-u*/run.json' if full else '*/run.json')):
    run = json.loads(path.read_text())
    starts.append(datetime.fromisoformat(run['measurement_start_utc'])-timedelta(seconds=run['warmup_s']))
    ends.append(datetime.fromisoformat(run['measurement_end_utc']))
    with (path.parent/'actions.csv').open() as f: a = list(csv.DictReader(f))
    with (path.parent/'http.csv').open() as f: h = list(csv.DictReader(f))
    group = [run['db'], run['api'], run['profile']]
    if full: group = [path.parent.name.split('-')[0],run['users']] + group
    rows.append(group + stats(a) + [round(len(a)/run['measurement_s'],3), round(len(h)/run['measurement_s'],3), sum(int(i['bytes']) for i in h)])
    for samples,key,out in [(a,'action',actions),(h,'operation',operations)]:
        groups = defaultdict(list)
        for sample in samples: groups[sample[key]].append(sample)
        for name,sub in groups.items(): out.append(group+[name]+stats(sub))
for filename,data,extra,tail in [('summary',rows,[],['actions_s','http_rps','response_bytes']),('actions',actions,['action'],[]),('operations',operations,['operation'],[])]:
    with (root/(filename+'.csv')).open('w',newline='') as f:
        w=csv.writer(f);w.writerow((['repeat','users'] if full else [])+['db','api','profile']+extra+['n','mean_ms','median_ms','p95_ms','errors']+tail);w.writerows(data)
lines=['# Пилот Locust','',f'Выполнено {len(rows)} из 12 прогонов. Пять пользователей, подключение 5/с, пауза между действиями 1 с, прогрев 60 с и измерение 60 с. Один повтор.', '',
       f'От начала первого прогрева до конца последнего измерения: {max(ends)-min(starts)}.','',
       '| БД | API | Профиль | Действия | Среднее, мс | Медиана, мс | p95, мс | Ошибки | Действий/с | HTTP RPS | Байт ответов |',
       '|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|']
if full:
    lines = ['# Полная серия Locust','',f'Выполнено {len(rows)} из 216. По три повтора; прогрев 60 с, окно измерения 300 с, пауза между действиями 1 с.', '',
             f'От начала первого прогрева до конца последнего измерения: {max(ends)-min(starts)}.', '',
             '| Повтор | Пользователи | БД | API | Профиль | Действия | Среднее, мс | Медиана, мс | p95, мс | Ошибки | Действий/с | HTTP RPS | Байт ответов |',
             '|'+'---|'*13]
lines += ['| '+' | '.join(map(str,row))+' |' for row in rows]
lines += ['', 'READ включает карточку книги, книгу с издательством и два отзыва читателя со связанными книгами. WRITE включает создание, изменение и удаление отзыва с тремя контрольными чтениями. MIXED выбирает 80% чтений и 20% циклов записи блоками по 15 действий. Для каждой конфигурации проверено исходное и конечное состояние каталога.',
          '', 'В таблице учтены действия, целиком попавшие в окно измерений, и их HTTP-запросы. Размер ответа указан после декодирования. Разбивка по действиям и отдельным операциям, включая контрольное чтение, доступна в actions.csv и operations.csv. Один короткий повтор подходит для проверки методики; выводы о масштабировании требуют полной серии.']
if full: lines[-1]=lines[-1].split(' Один короткий повтор')[0]
for img in sorted(root.glob('*/locust-ui.png')): lines.extend(['',f'![Locust {img.parent.name}]({img.relative_to(root)})'])
(root/'report.md').write_text('\n'.join(lines)+'\n')
