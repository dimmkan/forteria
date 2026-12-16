import shutil
import sys
from pathlib import Path

source = Path(sys.argv[1])
fixture = Path(__file__).resolve().parent
if (source / "VERSION").read_text().strip() != "19.6.3":
    raise SystemExit("unexpected Gitaly source version")

create = source / "internal/gitaly/service/repository/create_repository.go"
remove = source / "internal/gitaly/service/repository/remove.go"
create_old = '\trepository := req.GetRepository()\n'
create_new = create_old + '\tif err := forteriaTestControl(ctx, "CreateRepository", repository.GetRelativePath()); err != nil {\n\t\treturn nil, err\n\t}\n'
remove_old = '\trepository := in.GetRepository()\n'
remove_new = remove_old + '\tif err := forteriaTestControl(ctx, "RemoveRepository", repository.GetRelativePath()); err != nil {\n\t\treturn nil, err\n\t}\n'
for path, old, new in ((create, create_old, create_new), (remove, remove_old, remove_new)):
    contents = path.read_text()
    if contents.count(old) != 1:
        raise SystemExit(f"unexpected Gitaly handler source: {path}")
    path.write_text(contents.replace(old, new))
shutil.copyfile(fixture / "control.go", source / "internal/gitaly/service/repository/forteria_test_control.go")
