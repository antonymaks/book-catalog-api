"""Sequential single-generator Locust pilot. Run inside the catalog Compose network."""
from locust import HttpUser, constant, task
from locust.env import Environment
from locust.exception import StopUser
import locust
import gevent
from gevent.event import Event
import argparse
import csv
import hashlib
import itertools
import json
import random
import time
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path
import sys
import requests

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'tests'))
from selenium_evidence import Browser
from study_dataset import check_study_dataset

BOOK = 'id title description author {id name}'
REVIEW = 'id user_id:userId book_id:bookId rating text'


def utc():
    return datetime.now(timezone.utc).isoformat()


def require(ok, message):
    if not ok:
        raise ValueError(message)


def snapshot(host):
    data = {}
    for key in ('authors', 'books', 'users', 'publishers', 'reviews'):
        response = requests.get(host + '/' + key, timeout=30)
        response.raise_for_status()
        data[key] = sorted(response.json(), key=lambda row: row['id'])
    return data


def write_csv(path, fields, rows):
    with path.open('w', newline='') as f:
        writer = csv.writer(f)
        writer.writerow(fields)
        writer.writerows(rows)


def review_value(row):
    return int(row['id']), int(row['user_id']), int(row['book_id']), row['rating'], row['text']


class CatalogUser(HttpUser):
    wait_time = constant(1)

    def on_start(self):
        self.run = self.environment.case
        self.slot = next(self.run.slots)
        username = f'study-reader-{self.slot+1:03d}'
        self.uid = self.run.users[username]
        self.target = self.run.free[self.slot % len(self.run.free)]
        self.gql = self.run.api == 'graphql'
        self.phase = None
        self.calls = []
        self.pending = None
        response = self.client.post('/auth/login', json={'username':username, 'password':'study-reader-demo'}, timeout=10)
        response.raise_for_status()
        data = response.json()
        require(data['user']['id'] == self.uid, 'unexpected identity')
        self.client.headers['Authorization'] = 'Bearer ' + data['token']
        self.run.ready += 1
        self.run.gate.wait()

    def http(self, name, method, path, body=None, status=200, field=None):
        with self.client.request(method, path, json=body, name=name, catch_response=True, timeout=10) as r:
            error = ''
            try:
                require(r.status_code == status, f'HTTP {r.status_code}, expected {status}')
                value = None if status in (204,404) else r.json()
                if field:
                    require(not value.get('errors'), str(value.get('errors')))
                    value = value['data'][field]
                r.success()
                return value
            except Exception as exc:
                error = str(exc)
                r.failure(error)
                raise
            finally:
                self.calls.append((name, method, r.status_code, r.request_meta['response_time'], len(r.content or b''), error))

    def graph(self, name, query, variables, field):
        return self.http(name, 'POST', '/graphql', {'query':query,'variables':variables}, field=field)

    def book(self, bid, publisher, prefix):
        if self.gql:
            fields = BOOK + (' publisher {name}' if publisher else '')
            row = self.graph(prefix+'.book', 'query($id:ID!){book(id:$id){'+fields+'}}', {'id':str(bid)}, 'book')
            pub = (row.get('publisher') or {}).get('name')
        else:
            row = self.http(prefix+'.book','GET',f'/books/{bid}')
            pub = None
            if publisher and row.get('publisher_id'):
                pid = row['publisher_id']
                pub = self.http(prefix+'.publisher','GET',f'/publishers/{pid}')['name']
        result = (int(row['id']),row['title'],row['description'],int(row['author']['id']),row['author']['name'])
        return result + ((pub,) if publisher else ())

    def read(self, action):
        c = self.run
        if action in ('R1','R2'):
            pool = c.all_ids if action=='R1' else c.linked
            bid = self.rng.choice(pool)
            actual = self.book(bid,action=='R2',action)
            expected = c.book_values[bid]
            require(actual == (expected[:5] if action=='R1' else expected), 'book mismatch')
            return
        if self.gql:
            rows = self.graph('R3.reviews',
                'query($id:ID!){reviews(userId:$id){rating text book {title author{name} publisher{name}}}}',
                {'id':str(self.uid)},'reviews')
            values = [(r['rating'],r['text'],r['book']['title'],r['book']['author']['name'],
                       (r['book']['publisher'] or {}).get('name')) for r in rows]
        else:
            rows = self.http('R3.reviews','GET',f'/reviews?user_id={self.uid}')
            values = []
            for review in rows:
                bid = review['book_id']
                row = self.http('R3.book','GET',f'/books/{bid}')
                pid = row.get('publisher_id')
                pub = self.http('R3.publisher','GET',f'/publishers/{pid}')['name'] if pid else None
                values.append((review['rating'],review['text'],row['title'],row['author']['name'],pub))
        require(Counter(values)==c.reader_reviews[self.uid], 'reader reviews mismatch')

    def confirm(self, name, rid, content):
        if self.gql:
            row = self.graph(name,'query($id:ID!){review(id:$id){'+REVIEW+'}}',{'id':str(rid)},'review')
        else:
            row = self.http(name,'GET',f'/reviews/{rid}',status=200 if content else 404)
        if content:
            self.check_row(row,rid,content)
        else:
            require(row is None,'review survived deletion')

    def check_row(self,row,rid,content):
        require(review_value(row)==(rid,self.uid,self.target,content['rating'],content['text']), 'review mismatch')

    def write(self):
        initial = {'rating':3,'text':'Locust pilot initial'}
        updated = {'rating':5,'text':'Locust pilot updated'}
        if self.gql:
            row = self.graph('W.create','mutation($i:CreateReviewInput!){createReview(input:$i){'+REVIEW+'}}',
                             {'i':dict(initial,bookId=str(self.target))},'createReview')
        else:
            row = self.http('W.create','POST','/reviews',dict(initial,book_id=self.target),201)
        rid = self.pending = int(row['id'])
        self.check_row(row,rid,initial)
        self.confirm('W.read_created',rid,initial)
        if self.gql:
            row = self.graph('W.update','mutation($id:ID!,$i:UpdateReviewInput!){updateReview(id:$id,input:$i){'+REVIEW+'}}',
                             {'id':str(rid),'i':updated},'updateReview')
        else:
            row = self.http('W.update','PUT',f'/reviews/{rid}',updated)
        self.check_row(row,rid,updated)
        self.confirm('W.read_updated',rid,updated)
        if self.gql:
            require(self.graph('W.delete','mutation($id:ID!){deleteReview(id:$id)}',{'id':str(rid)},'deleteReview') is True,'delete failed')
        else:
            self.http('W.delete','DELETE',f'/reviews/{rid}',status=204)
        self.pending = None
        self.confirm('W.read_deleted',rid,None)

    @task
    def action(self):
        c = self.run
        now = time.perf_counter()
        if now>=c.end:
            raise StopUser()
        measured = now>=c.start
        if self.phase != measured:
            self.phase = measured
            self.rng = random.Random(4200+self.slot+(10000 if measured else 0))
            self.plan = []
        if not self.plan:
            self.plan = list(c.plan)
            self.rng.shuffle(self.plan)
        action = self.plan.pop()
        self.calls = []
        error = ''
        try:
            if action=='W':
                self.write()
            else:
                self.read(action)
        except Exception as exc:
            error = str(exc)
            c.errors.append((self.slot,action,error))
        finish = time.perf_counter()
        if measured and finish<=c.end:
            seq = len(c.actions)+1
            c.actions.append((seq,self.slot,action,now-c.start,(finish-now)*1000,error))
            c.http.extend((seq,self.slot,action,*call) for call in self.calls)
        if error:
            if not getattr(c, 'full', False):
                raise StopUser()
            self.on_stop()
            self.pending = None

    def on_stop(self):
        if getattr(self,'pending',None):
            self.client.delete(f'/reviews/{self.pending}', name='cleanup',timeout=10)


class Case:
    def __init__(self, rows, api, profile):
        self.api = api
        self.plan = {'READ':['R1','R2','R3'], 'WRITE':['W'], 'MIXED':['R1','R2','R3']*4+['W']*3}[profile]
        self.slots = itertools.count()
        self.ready = 0
        self.gate = Event()
        self.actions,self.http,self.errors = [],[],[]
        pubs = {p['id']:p['name'] for p in rows['publishers']}
        self.users = {u['username']:u['id'] for u in rows['users']}
        self.book_values = {b['id']:(b['id'],b['title'],b['description'],b['author']['id'],b['author']['name'],
                                     pubs.get(b.get('publisher_id'))) for b in rows['books']}
        self.all_ids = sorted(self.book_values)
        self.linked = [bid for bid in self.all_ids if self.book_values[bid][-1]]
        reviewed = {r['book_id'] for r in rows['reviews']}
        self.free = [bid for bid in self.all_ids if bid not in reviewed]
        self.reader_reviews = {}
        for r in rows['reviews']:
            book=self.book_values[r['book_id']]
            self.reader_reviews.setdefault(r['user_id'],Counter())[(r['rating'],r['text'],book[1],book[4],book[5])]+=1


def run_case(args, host, baseline, db, api, profile):
    out=args.output/f'{db}-{api}-{profile.lower()}'
    out.mkdir()
    require(snapshot(host)==baseline,'dirty initial catalog')
    case=Case(baseline,api,profile)
    case.full = args.next_full
    env=Environment(user_classes=[CatalogUser],host=host,stop_timeout=12)
    env.case=case
    runner=env.create_local_runner()
    users=args.users
    info={'db':db,'api':api,'profile':profile,'users':users,'spawn_rate':5,'warmup_s':args.warmup,
          'measurement_s':args.seconds,'think_s':1,'locust':locust.__version__}
    try:
        runner.start(users,spawn_rate=5)
        with gevent.Timeout(60, RuntimeError('login timeout')):
            while case.ready!=users:
                gevent.sleep(.05)
        case.start=time.perf_counter()+args.warmup
        case.end=case.start+args.seconds
        case.gate.set()
        gevent.sleep(max(0,case.start-time.perf_counter()))
        env.stats.reset_all()
        info['measurement_start_utc']=utc()
        gevent.sleep(max(0,case.end-time.perf_counter()))
        info['measurement_end_utc']=utc()
        runner.stop()
        write_csv(out/'actions.csv',['seq','slot','action','start_s','elapsed_ms','error'],case.actions)
        write_csv(out/'http.csv',['seq','slot','action','operation','method','status','elapsed_ms','bytes','error'],case.http)
        info['actions']=len(case.actions)
        info['http']=len(case.http)
        info['errors']=case.errors
        info['restored']=snapshot(host)==baseline
        (out/'run.json').write_text(json.dumps(info,indent=2))
        print(db,api,profile,info['actions'],'actions',info['http'],'HTTP','errors',len(case.errors),'restored',info['restored'],flush=True)
        require(info['restored'] and (case.full or not case.errors) and info['actions']>0,'failed run or catalog mismatch')
        if args.webdriver and profile=='MIXED':
            ui=env.create_web_ui('0.0.0.0',8089)
            try:
                browser=Browser(args.webdriver)
                try:
                    browser.command('POST','/window/rect',{'width':1500,'height':1150})
                    browser.command('POST','/url',{'url':args.ui})
                    browser.wait('document.body.innerText.includes("W.create")')
                    browser.screenshot(out/'locust-ui.png')
                finally:
                    browser.command('DELETE','')
            finally:
                ui.stop()
    finally:
        runner.quit()


def run_next_full(args, hosts, baseline):
    import fcntl
    from tempfile import mkdtemp
    from copy import copy

    root = args.output
    order = [('postgres', 'rest'), ('mongo', 'graphql'), ('mongo', 'rest'), ('postgres', 'graphql')]
    with (root / '.series.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        for repeat in range(3):
            for users in (1, 5, 10, 25, 50, 100):
                for profile in ('READ', 'WRITE', 'MIXED'):
                    for db, api in order[repeat:] + order[:repeat]:
                        name = f'r{repeat+1}-u{users:03d}-{db}-{api}-{profile.lower()}'
                        final = root / name
                        if final.exists():
                            saved = json.loads((final/'run.json').read_text())
                            require(saved['restored'] and saved['measurement_s']==300 and
                                    saved['warmup_s']==60 and saved['users']==users, 'invalid checkpoint: '+name)
                            continue
                        params = copy(args)
                        params.users, params.warmup, params.seconds = users, 60, 300
                        if repeat or users != 5:
                            params.webdriver = None
                        # Failed attempts retain their diagnostics outside committed checkpoints.
                        params.output = Path(mkdtemp(prefix='.attempt-'+name+'-', dir=root))
                        run_case(params, hosts[db], baseline[db], db, api, profile)
                        (params.output/f'{db}-{api}-{profile.lower()}').rename(final)
                        params.output.rmdir()
                        print('Checkpoint:', name, flush=True)
                        return
        print('All 216 checkpoints complete', flush=True)


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--output',type=Path,required=True)
    parser.add_argument('--warmup',type=int,default=60)
    parser.add_argument('--seconds',type=int,default=60)
    parser.add_argument('--users',type=int,default=5,choices=range(1,101))
    parser.add_argument('--webdriver')
    parser.add_argument('--ui',default='http://loadgen:8089')
    parser.add_argument('--resume',action='store_true')
    parser.add_argument('--next-full',action='store_true',
                        help='Run at most one outstanding case of the 216-case series, then exit')
    args=parser.parse_args()
    # Locust parses sys.argv again when constructing its web dashboard.
    sys.argv[1:] = []
    args.output.mkdir(parents=True,exist_ok=True)
    hosts={db:f'http://app-{db}:8080' for db in ('postgres','mongo')}
    baseline={}
    for db,host in hosts.items():
        def get(base,path):
            r=requests.get(base+path,timeout=30)
            r.raise_for_status()
            return r.json()
        def graph(base,query):
            r=requests.post(base+'/graphql',json={'query':query},timeout=30)
            r.raise_for_status()
            payload=r.json()
            require(not payload.get('errors'),'fixture GraphQL error')
            return payload['data']
        check_study_dataset(host,get,graph,ROOT/'data/prepared')
        baseline[db]=snapshot(host)
    require(baseline['postgres']==baseline['mongo'],'initial catalog IDs or records differ')
    if args.next_full:
        run_next_full(args, hosts, baseline)
        return
    for profile in ('READ','WRITE','MIXED'):
        for db,api in [('postgres','rest'),('mongo','graphql'),('mongo','rest'),('postgres','graphql')]:
            path=args.output/f'{db}-{api}-{profile.lower()}'/'run.json'
            if args.resume and path.exists():
                old=json.loads(path.read_text())
                require(old['users']==args.users and old['measurement_s']==args.seconds and old['warmup_s']==args.warmup and old['restored'] and not old['errors'],'incompatible resume')
                continue
            run_case(args,hosts[db],baseline[db],db,api,profile)


if __name__=='__main__':
    main()
