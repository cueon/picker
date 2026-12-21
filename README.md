# 픽리스트

이사, 입학, 캠핑 입문처럼 한꺼번에 살 게 많은 사람이 "뭐 사지?"를 한 장에서 정리하도록 돕는 웹 서비스입니다.

**지금은 이렇게 합니다.** 냉장고, 세탁기, 전자레인지처럼 항목마다 검색하고 후기를 뒤져서 후보를 모읍니다. 항목이 열 개면 검색도 열 번입니다.

**픽리스트로는 이렇게 됩니다.** 물건이나 브랜드를 검색하면(예: "냉장고", "청소기", "삼성전자") AI 서비스가 가장 많이 추천한 브랜드 순위와 지난주 대비 변화가 나옵니다. 한꺼번에 살 때는 "자취 시작" 같은 상황을 고르면 항목마다 상위 3개 브랜드를 영수증 모양 체크리스트 한 장으로 보여 주고, 그 상황에서 AI가 가장 자주 추천한 브랜드도 한 줄로 알려 줍니다. 후보를 좁힌 다음 "사러 가기"로 쇼핑 검색에 이어집니다.

그 밖에 이런 기능이 있습니다.
- 브랜드 명함: 브랜드가 어떤 카테고리에 몇 위로 올라 있는지, 어떤 브랜드와 함께 추천되는지 보여 줍니다.
- 내 물건 영수증: 가진 물건을 여러 개 적으면 AI 순위에서 몇 위인지 줄마다 알려 줍니다. 확신이 없으면 순위를 적지 않고 되묻습니다.

순위는 "AI가 많이 추천한 정도"이고 제품의 품질이나 판매 순위가 아닙니다. 가격과 후기는 다루지 않습니다.

순위 데이터는 [GenRank.com](https://www.genrank.com) API를 주 1회 수집한 것입니다. 화면마다 출처와 기준 주차를 표시합니다.

## 구조

```
cmd/                      실행 파일 (설정을 읽고 조립만 한다)
  server/                 서비스 본체
  probe/                  API 키를 받은 직후 응답 형태를 확인하는 도구
domain/                   서비스의 규칙. DB, HTTP, 파일을 모른다
  ranking/                GenRank가 주는 순위 데이터의 모양, 순위 변화 계산
  directory/              카테고리 이름과 용어로 찾기 (검색)
  match/                  이름 정규화, 별칭, 부분 일치, 오타 후보
  index/                  브랜드 기준 색인, 명함 요약, 함께 나오는 브랜드
  receipt/                내 물건 영수증 줄 판정
  situation/              상황 체크리스트 (자취 시작 등) 판정
application/             주간 흐름
  collector/              카테고리 수집 (호출 간격, 429 재시도, 이어받기)
  snapshot/               원본 순위를 메모리 상태로 만들고 교체, 주 단위 갱신 판단
  lookup/                 검색과 카테고리 순위 답하기, 호출 상한(하루 예산)
infrastructure/           바깥 세계와 닿는 곳
  genrank/                GenRank API 클라이언트
  store/                  PostgreSQL 저장 (스냅샷, 원본 응답 JSONB), 마이그레이션
  catalog/                data/ 파일 로더
api/                      JSON API와 정적 화면 서빙
web/                      Next.js 화면 (빌드 결과를 서버에 embed)
data/                     별칭, 상황 목록, 수집 대상 카테고리
test/                     통합 테스트, 임시 DB 도구, 폴더 의존 규칙 테스트
```

데이터 흐름: `genrank → collector → store(원본 JSON) → snapshot(메모리 색인) → api → web`

의존은 안쪽으로만 향합니다.

| 폴더 | import 할 수 있는 곳 |
|---|---|
| `domain` | `domain` 안만 |
| `application` | `domain` |
| `infrastructure` | `domain`, `application` (application이 정의한 인터페이스를 구현) |
| `api` | `domain`, `application` |
| `cmd` | 전부 |

이 규칙은 `test/architecture`가 검사하므로, 어긴 import가 들어오면 테스트가 실패합니다.

## 실행

필요한 것: Go 1.27, Node 26 + pnpm, Docker.

```bash
docker compose up -d                  # PostgreSQL
cp .env.example .env                  # GENRANK_API_KEY 입력
(cd web && pnpm install && pnpm build)
set -a; . ./.env; set +a
go run ./cmd/server                   # http://localhost:8080
```

키를 받은 직후에는 응답 형태를 먼저 확인합니다.

```bash
GENRANK_API_KEY=... go run ./cmd/probe        # 카테고리 목록, 순위 응답, 호출 한도 헤더 출력
```

서버는 시작하면 카테고리 목록을 API에서 받아 전체를 수집합니다(목록 엔드포인트가 없으면 `data/categories.txt`를 사용). 호출 간격은 `COLLECT_CALL_INTERVAL`(기본 3초, 분당 20회)로 조절하고, 이후 주가 바뀌면 자동으로 다시 수집합니다.

`GENRANK_API_KEY`가 없으면 수집하지 않고 저장된 데이터만 서빙합니다.

### API 키와 호출 한도

- 키는 `grk_`로 시작하고 [GenRank.com/api-key](https://www.genrank.com/api-key)에서 계정당 하나 받습니다. 한 번만 보여 주므로 바로 옮겨 둡니다.
- 로컬은 `.env`(git 제외), 배포는 Kubernetes Secret 같은 비밀 저장소에 `GENRANK_API_KEY`로 둡니다. 브라우저 코드와 git에는 넣지 않습니다. 이 API는 서버에서만 부를 수 있습니다(CORS 없음).
- 사이트에서 받은 키의 한도는 분당 10회, 하루 100회, 한 달 1,000회입니다. 그래서 호출 간격 기본값은 7초이고(`COLLECT_CALL_INTERVAL`), 수집 대상은 전체 카테고리가 아니라 `data/situations.yml`이 쓰는 카테고리와 `data/categories.txt`입니다. 한 번 수집에 카테고리 수만큼 호출합니다.
- 분당 한도(429 `RATE_LIMITED`)에 걸리면 `Retry-After`만큼 기다렸다 한 번 다시 부릅니다. 일일 또는 월 한도(`QUOTA_EXCEEDED`)가 소진되면 그 수집은 멈추고, 한도가 풀린 뒤 다음 확인 때 이어서 받습니다.
개발 중에는 `pnpm dev`(3000)를 켜면 `/api`가 8080으로 전달됩니다.

### 배포 이미지

```bash
docker build --build-arg NEXT_PUBLIC_SITE_URL=https://배포주소 -t picklist .
```

`NEXT_PUBLIC_SITE_URL`은 링크 미리보기 이미지의 절대 주소에만 쓰이고, 비워도 서비스는 동작합니다.

## 테스트

```bash
go vet ./... && go test ./...                 # PostgreSQL 없이 도는 단위 테스트
(cd web && pnpm test && pnpm typecheck)

# PostgreSQL 통합 테스트(저장소, 수집→서빙 전체 흐름). 테스트마다 임시 DB를 만들고 지웁니다.
docker compose up -d
TEST_DATABASE_URL='postgres://picklist:picklist@localhost:5432/picklist?sslmode=disable' go test ./... -count=1
```

`TEST_DATABASE_URL`이 없으면 통합 테스트는 건너뜁니다.

## 동작 규칙

- 이름 매칭: 정규화(전각, 대소문자, 공백, 특수문자, 괄호 설명은 무시) → 정확 일치 → 별칭 → 하나뿐인 부분 일치 → 오타 후보 순입니다. 확신이 없으면 순위를 적지 않고 "혹시 ○○?"로 되묻습니다.
- 한 카테고리에 같은 브랜드가 여러 표기로 있으면 가장 높은 순위만 셉니다.
- 순위 변화는 GenRank 응답의 `previous_rank`(직전 주 순위)로 계산하므로 첫 수집부터 보입니다. 카테고리 전체에 지난주 순위가 없으면(새 카테고리 등) 비교하지 않고, 일부만 없으면 그 브랜드는 NEW로 표시합니다.
- "AI가 가장 자주 추천한 브랜드"는 한 상황의 항목 중 둘 이상에서 상위 3개에 든 브랜드를 많이 든 순서로 보여 줍니다. 동점이면 순위 합이 좋은 쪽이 앞섭니다.
- 새 수집이 실패하면 이전 스냅샷을 계속 서빙합니다.
- 영수증은 URL에만 담기고, 서버에 입력을 저장하지 않습니다.

- 검색은 이 순서로 찾습니다. 1) 카테고리 이름(예: "청소기") 2) `data/terms.yml`의 용어(예: "냉장고"는 "대형 가전") 3) 둘 다 없고 브랜드 이름도 아닐 때만 GenRank의 질문 검색(예: "냄비 추천"). 3번의 답은 그 주 동안 기억하므로 같은 검색은 호출을 쓰지 않습니다.
- 카테고리 목록(622개, 각 카테고리의 상위 3개 브랜드 포함)은 주 1회 한 번 받아 저장하고, 검색 결과 미리보기는 거기서 나옵니다. 목록 없이 수집된 주(검색 기능이 생기기 전이거나 내려받기에 실패한 경우)는 다음 확인 때 목록만 한 번 더 받아 채웁니다.
- 수집하지 않은 카테고리의 전체 순위는 처음 볼 때 한 번만 받아 그 주 스냅샷에 저장합니다. 목록에 없는 키는 호출 없이 404입니다. 방문자가 쓰는 호출은 하루 `LOOKUP_DAILY_BUDGET`회(기본 150)로 막고, GenRank가 일일 한도를 알리면 다음 날까지 멈춥니다. 한도가 끝나면 상위 3개만 보여 줍니다.
- 검색과 카테고리 순위는 방문자별로 분당 `SEARCH_PER_MINUTE`회(기본 30)로 제한합니다.

- 캐시: 데이터 응답은 5분 동안 보관하게 하고(`Cache-Control: public, max-age=300`), `ETag`로 다시 물으면 본문 없이 304로 답합니다. 상위 3개만 있는 카테고리 화면과 한도 때문에 제한된 검색은 30초만, 오류와 영수증과 준비 중 응답은 보관하지 않습니다. 해시가 붙은 정적 파일(`/_next/static/`)은 1년, 나머지 정적 파일은 매번 `ETag`로 확인합니다. 화면도 받은 답을 몇 분 동안 메모리에 기억해서 뒤로 가기나 같은 검색은 바로 보입니다.

- 다크 모드: 기기 설정을 따르고, 헤더 버튼(자동, 다크, 라이트)으로 직접 고를 수 있습니다. 고른 값은 이 브라우저에만 저장됩니다. 영수증은 이미지로 저장되는 부분이라 다크 모드에서도 밝은 종이로 둡니다.

- 글꼴은 [Pretendard](https://github.com/orioncactus/pretendard)(SIL OFL 1.1)를 앱과 함께 내려줍니다. 화면에 나오는 글자가 든 조각만 받는 동적 서브셋을 쓰고, 영수증 이미지에도 같은 글꼴이 들어갑니다. 그림(첫 화면의 영수증과 돋보기, 빈 결과와 오류 그림)은 SVG로 직접 그렸고, 색은 CSS 변수라서 라이트와 다크에 맞게 바뀝니다. 공유 미리보기 이미지의 원본은 `web/og/og.html`입니다.

## AI 도구 사용

코드 작성에 Claude Code를 사용했습니다.
