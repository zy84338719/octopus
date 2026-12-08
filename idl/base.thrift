
struct Empty {}

struct PageRequest {
    1: optional i32 page (api.query="page")
    2: optional i32 pageSize (api.query="pageSize")
    3: optional string keyword (api.query="keyword")
}
