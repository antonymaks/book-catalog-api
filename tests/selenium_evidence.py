"""Record browser acceptance evidence via Selenium Grid's W3C WebDriver endpoint."""
import argparse
import base64
import hashlib
import html
import json
import subprocess
import time
from datetime import datetime, timezone
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
ELEMENT = 'element-6066-11e4-a52e-4f735466cecf'
TARGET = 'A Clockwork Orange'
SEED = 'Animal Farm'


def utc():
    return datetime.now(timezone.utc).isoformat(timespec='milliseconds')


class Browser:
    def __init__(self, endpoint):
        self.endpoint = endpoint.rstrip('/')
        self.session = ''
        data = self.command('POST', '/session', {'capabilities': {'alwaysMatch': {
            'browserName': 'chrome', 'goog:chromeOptions': {'args': ['--headless=new']}}}})
        self.session = '/session/' + data['sessionId']
        self.capabilities = data['capabilities']

    def command(self, method, path, body=None):
        data = None if body is None else json.dumps(body).encode()
        req = Request(self.endpoint + self.session + path, method=method, data=data,
                      headers={'Content-Type': 'application/json'})
        try:
            with urlopen(req, timeout=60) as response:
                return json.load(response)['value']
        except HTTPError as err:
            value = json.load(err)['value']
            raise RuntimeError(value.get('message', value.get('error'))) from err

    def js(self, script, *args):
        return self.command('POST', '/execute/sync', {'script': script, 'args': list(args)})

    def wait(self, expression):
        deadline = time.monotonic() + 25
        while time.monotonic() < deadline:
            if self.js('return ' + expression):
                return
            time.sleep(.15)
        raise TimeoutError(expression)

    def element(self, selector):
        return '/element/' + self.command('POST', '/element', {'using': 'css selector', 'value': selector})[ELEMENT]

    def click(self, selector):
        self.command('POST', self.element(selector) + '/click', {})

    def fill(self, selector, text):
        el = self.element(selector)
        self.command('POST', el + '/clear', {})
        self.command('POST', el + '/value', {'text': text})

    def screenshot(self, path):
        self.js('window.scrollTo(0, 0)')
        path.write_bytes(base64.b64decode(self.command('GET', '/screenshot')))


def login(browser, username):
    browser.fill('#username', username)
    browser.fill('#password', 'study-reader-demo')
    browser.click('#loginButton')
    browser.wait(f'currentUser?.username === {json.dumps(username)} && '
                 'document.querySelector("#books")?.textContent.includes("В список")')


def open_reviews(browser, title):
    browser.fill('#searchInput', title)
    browser.click('#searchButton')
    browser.wait('document.querySelectorAll("#books button[aria-expanded]").length===1 && '
                 f'document.querySelector("#books tbody tr")?.cells[1]?.textContent==={json.dumps(title)} && '
                 'document.querySelector("#books button[aria-expanded]")?.getAttribute("aria-expanded")==="false"')
    browser.click('#books button[aria-expanded]')
    browser.wait('document.querySelector("#books form")')


def reviews(browser):
    return browser.js('return Array.from(document.querySelectorAll("#books tbody p"), x => x.textContent)')


def check(condition, message):
    if not condition:
        raise AssertionError(message)


def scenario(b, args, db, api, record):
    def step(label):
        record['steps'].append({'utc': utc(), 'check': label})

    def capture(stage):
        file = f'{db}-{api}-{stage}.png'
        b.screenshot(args.output / file)
        record['screenshots'].append(file)

    b.command('POST', '/window/rect', {'width': 1440, 'height': 1350})
    b.command('POST', '/url', {'url': args.postgres})
    # Services use internal Compose DNS when Chromium runs in the test network.
    # reload() updates the actual application selectors, connection and session.
    b.command('POST', '/execute/async', {
        'script': 'DATABASES.postgres=arguments[0]; DATABASES.mongo=arguments[1]; '
                  'currentDB=arguments[2];currentAPI=arguments[3];reload().then(arguments[4])',
        'args': [args.postgres, args.mongo, db, api]})
    b.wait(f'document.querySelector("#apiSelect").value==="{api}" && '
           f'document.querySelector("#dbSelect").value==="{db}" && statusElement.textContent==="Сервер доступен"')
    login(b, 'study-reader-001')
    step('Вход учебного читателя и подключение к выбранной конфигурации')
    open_reviews(b, SEED)
    check(len(reviews(b)) == 4 and b.js('return document.querySelector("#books tbody tr").cells[3].textContent') ==
          'Учебное издательство 01', 'Unexpected seeded reviews or publisher')
    check(b.js('return document.querySelectorAll("#books p button").length') == 1, 'Expected one owner control')
    step('Animal Farm: издательство 01, четыре отзыва, управление одним собственным отзывом')
    open_reviews(b, TARGET)
    check(not reviews(b), 'Use a disposable catalog with an empty target book')
    created = f'Selenium · {db}/{api} · исходный отзыв'
    updated = f'Selenium · {db}/{api} · обновлённый отзыв'
    b.fill('#books input[name=rating]', '4')
    b.fill('#books textarea', created)
    b.click('#books form button')
    b.wait(f'document.querySelector("#books p")?.textContent.includes({json.dumps("4/5 · "+created)})')
    step('Создание отзыва с оценкой 4 и проверка его появления')
    b.fill('#books input[name=rating]', '5')
    b.fill('#books textarea', updated)
    b.click('#books form button')
    b.wait(f'document.querySelector("#books p")?.textContent.includes({json.dumps("5/5 · "+updated)})')
    open_reviews(b, TARGET)
    check(len(reviews(b)) == 1 and '5/5 · '+updated in reviews(b)[0], 'Update did not persist')
    step('Изменение оценки на 5 и текста, повторное чтение с сервера')
    capture('updated')
    b.click('#logoutButton')
    b.wait('!currentUser && !authSection.classList.contains("hidden")')
    login(b, 'study-reader-002')
    open_reviews(b, TARGET)
    check(len(reviews(b)) == 1 and updated in reviews(b)[0] and
          b.js('return !document.querySelector("#books p button") && document.querySelector("#books textarea").value===""'
               ' && document.querySelector("#books form button").textContent==="Добавить отзыв"'),
          'Another reader should only see the create form')
    step('Другой читатель видит отзыв и только форму добавления своего отзыва')
    capture('other-reader')
    b.click('#logoutButton')
    b.wait('!currentUser && !authSection.classList.contains("hidden")')
    login(b, 'study-reader-001')
    open_reviews(b, TARGET)
    b.click('#books p button')
    b.wait('document.querySelector("#books form button")?.textContent==="Добавить отзыв" && !document.querySelector("#books p")')
    open_reviews(b, TARGET)
    check(not reviews(b) and b.js('return document.querySelector("#books").textContent.includes("Отзывов пока нет.")'),
          'Deletion did not persist')
    step('Удаление владельцем и подтверждение пустого списка при повторном чтении')
    capture('deleted')


def source_info():
    def git(*args):
        return subprocess.check_output(['git', *args], cwd=ROOT, text=True).strip()
    inputs = ['books.csv', 'book_publishers.csv', 'reviews.csv']
    digest = hashlib.sha256()
    for folder in ('cmd', 'internal', 'graph', 'web', 'migrations', 'docker'):
        for file in sorted((ROOT/folder).rglob('*')):
            if file.is_file():
                digest.update(file.relative_to(ROOT).as_posix().encode() + b'\0')
                digest.update(hashlib.sha256(file.read_bytes()).digest())
    return {'commit': git('rev-parse', 'HEAD'), 'changes': git('status', '--short'),
            'application_tree_sha256': digest.hexdigest(),
            'scenario_sha256': hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
            'csv_sha256': {f: hashlib.sha256((ROOT/'data/prepared'/f).read_bytes()).hexdigest() for f in inputs}}


def render_report(result, directory):
    esc = html.escape
    def photo(name):
        encoded = base64.b64encode((directory/name).read_bytes()).decode()
        return f'<figure><img alt="{esc(name)}" src="data:image/png;base64,{encoded}"><figcaption>{esc(name)}</figcaption></figure>'
    parts = ['<!doctype html><html lang="ru"><meta charset="utf-8"><title>Протокол Selenium — книжный каталог</title>',
             '<style>body{font:16px/1.5 system-ui;max-width:1100px;margin:2em auto;padding:0 20px}img{max-width:100%;border:1px solid #bbb}figure{margin:1em 0}code{overflow-wrap:anywhere}section{break-before:page}</style>',
             '<h1>Протокол функционального тестирования Selenium</h1>',
             f'<p>Книжный каталог · {esc(result["start"])} — {esc(result["end"])} (UTC)</p>',
             f'<p>Успешные сценарии: {sum(r["status"]=="PASS" for r in result["runs"])} из {len(result["runs"])}. '
             'Selenium Grid управлял Chromium по протоколу W3C WebDriver. Проверялись пользовательские действия через форму приложения.</p>',
             f'<p>Базовый коммит <code>{esc(result["source"]["commit"])}</code>. '
             'Состояние рабочей копии и контрольные суммы CSV сохранены в results.json.</p>']
    for r in result['runs']:
        parts.extend([f'<section><h2>{esc(r["api"].upper())} / {esc(r["database"])} — {esc(r["status"])}</h2>',
                      f'<p>Chromium {esc(r.get("browser","—"))}, Selenium {esc(result["grid_version"])}. '
                      f'Сеанс <code>{esc(r.get("session","—"))}</code></p>', '<ol>'])
        parts.extend(f'<li>{esc(s["check"])} · {esc(s["utc"])}</li>' for s in r['steps'])
        parts.append('</ol>')
        if 'error' in r:
            parts.append('<p>'+esc(r['error'])+'</p>')
        parts.extend(photo(name) for name in r['screenshots'])
        parts.append('</section>')
    (directory/'report.html').write_text('\n'.join(parts)+'</html>',encoding='utf-8')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--webdriver', required=True)
    parser.add_argument('--postgres', required=True, help='PostgreSQL application URL as seen by Chromium')
    parser.add_argument('--mongo', required=True, help='MongoDB application URL as seen by Chromium')
    parser.add_argument('--output', type=Path, required=True, help='Empty directory for a new run')
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    if any(args.output.iterdir()):
        parser.error('Choose an empty output directory')
    with urlopen(args.webdriver.rstrip('/')+'/status', timeout=20) as res:
        nodes = json.load(res)['value']['nodes']
    result = {'start': utc(), 'grid_version': nodes[0]['version'], 'source': source_info(), 'runs': []}
    for db in ('postgres','mongo'):
        for api in ('rest','graphql'):
            run = {'database':db,'api':api,'status':'FAIL','steps':[],'screenshots':[]}
            result['runs'].append(run)
            b = None
            try:
                b = Browser(args.webdriver)
                run.update(session=b.session.split('/')[-1], browser=b.capabilities['browserVersion'])
                scenario(b,args,db,api,run)
                run['status']='PASS'
            except Exception as err:
                run['error']=str(err)
                if b:
                    file=f'{db}-{api}-failure.png'
                    b.screenshot(args.output/file)
                    run['screenshots'].append(file)
            finally:
                if b:
                    b.command('DELETE','')
            print(db,api,run['status'],run.get('error',''),flush=True)
    result['end']=utc()
    result['screenshot_sha256'] = {
        file.name: hashlib.sha256(file.read_bytes()).hexdigest()
        for file in sorted(args.output.glob('*.png'))
    }
    (args.output/'results.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    render_report(result,args.output)
    return int(any(r['status']!='PASS' for r in result['runs']))


if __name__ == '__main__':
    raise SystemExit(main())
