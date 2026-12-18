# 픽리스트

"뭐 사지?" 할 때 쓰는 서비스입니다. 자취 시작처럼 한꺼번에 살 게 많은 상황을 고르면, 항목마다 AI가 꼽은 상위 3개 브랜드를 영수증 모양 체크리스트로 보여 주고 쇼핑 검색 링크로 이어 줍니다. 브랜드를 누르면 어떤 카테고리에 몇 위로 올라 있는지 "명함"을 볼 수 있고, 내 물건을 직접 적어 순위를 확인하는 영수증도 있습니다. 가격과 후기는 다루지 않습니다.

순위 데이터는 [GenRank.com](https://www.genrank.com) API를 주 1회 수집한 것입니다. 화면마다 출처와 기준 주차를 표시합니다.

## 구조

```
cmd/                      실행 파일 (설정을 읽고 조립만 한다)
  server/                 서비스 본체
  probe/                  API 키를 받은 직후 응답 형태를 확인하는 도구
domain/                   서비스의 규칙. DB, HTTP, 파일을 모른다
  ranking/                GenRank가 주는 순위 데이터의 모양
  match/                  이름 정규화, 별칭, 부분 일치, 오타 후보
  index/                  브랜드 기준 색인, 명함 요약, 함께 나오는 브랜드
  receipt/                내 물건 영수증 줄 판정
  situation/              상황 체크리스트 (자취 시작 등) 판정
application/             주간 흐름
  collector/              카테고리 수집 (호출 간격, 429 재시도, 이어받기)
  snapshot/               원본 순위를 메모리 상태로 만들고 교체, 주 단위 갱신 판단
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
개발 중에는 `pnpm dev`(3000)를 켜면 `/api`가 8080으로 전달됩니다.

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
- 새 수집이 실패하면 이전 스냅샷을 계속 서빙합니다.
- 영수증은 URL에만 담기고, 서버에 입력을 저장하지 않습니다.

## AI 도구 사용

코드 작성에 Claude Code를 사용했습니다.
