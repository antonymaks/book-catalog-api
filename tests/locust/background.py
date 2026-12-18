"""Run one checkpoint per child process; publish status even during a long run."""
import json
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

root = Path(sys.argv[1])
root.mkdir(parents=True, exist_ok=True)
started = time.time()
last_hour = -1


def update(state):
    global last_hour
    files = sorted(root.glob('r*-u*/run.json'))
    completed = [json.loads(p.read_text()) for p in files]
    elapsed = time.time() - started
    live = sorted(root.glob('.attempt-*/'), key=lambda p:p.stat().st_mtime)
    active = live[-1].name[9:].rsplit('-',1)[0] if live and state=='Выполняется' else '—'
    now = datetime.now(timezone.utc).isoformat(timespec='seconds')
    message = (f'{now} · {state} · завершено {len(files)}/216 · текущий прогон {active} · '
               f'ошибок в завершённых прогонах {sum(len(r["errors"]) for r in completed)} · '
               f'прошло {elapsed/3600:.2f} ч с запуска контроллера')
    temp = root/'status.tmp'
    temp.write_text('# Полная серия Locust\n\n'+message+'\n')
    temp.replace(root/'status.md')
    hour = int(elapsed//3600)
    if hour != last_hour or state!='Выполняется':
        with (root/'hourly.md').open('a') as f:
            print('- '+message,file=f)
        last_hour=hour
    return len(files)


try:
    while update('Выполняется') < 216:
        child=subprocess.Popen([sys.executable,'-u','tests/locust/pilot.py','--next-full','--output',str(root),
                                '--webdriver','http://series-browser:4444'])
        while child.poll() is None:
            update('Выполняется')
            time.sleep(10)
        if child.returncode:
            raise RuntimeError(f'worker exited {child.returncode}')
        if (root/'PAUSE').exists():
            update('Пауза после контрольной точки')
            sys.exit(0)
    subprocess.run([sys.executable,'tests/locust/report.py',str(root)],check=True)
    update('Завершено')
except Exception:
    update('Остановлено из-за ошибки; см. журнал контейнера')
    raise
