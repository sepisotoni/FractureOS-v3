"""Stage the pinned Microsoft SimpleAudioSample and apply the FractureOS patch."""

import argparse
import hashlib
import io
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile


PINNED_REVISION = "bc620750290b6bd463a8168ade5e54255ab9cac7"
SAMPLE = Path("audio/simpleaudiosample")
HERE = Path(__file__).resolve().parent
PATCH = HERE / "render-only.patch"


def prepare(repository: Path, output: Path) -> None:
    stamp = "1\n" + PINNED_REVISION + "\n" + hashlib.sha256(PATCH.read_bytes()).hexdigest() + "\n"
    if output.exists():
        existing = output / ".source-revision"
        if existing.is_file() and existing.read_text(encoding="ascii") == stamp:
            return
        raise SystemExit(f"Source directory already exists with different contents: {output}. Pick a new --output path.")

    archive = subprocess.check_output(
        ["git", "-C", str(repository), "archive", "--format=zip", PINNED_REVISION, str(SAMPLE.as_posix()), "LICENSE"]
    )
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(io.BytesIO(archive)) as sample, tempfile.TemporaryDirectory(dir=output.parent) as temporary:
        temporary = Path(temporary)
        staged = temporary / "source"
        staged.mkdir()
        for name in sample.namelist():
            path = Path(name)
            if name.endswith("/") or not path.is_relative_to(SAMPLE / "Source"):
                continue
            local = staged / path.relative_to(SAMPLE)
            local.parent.mkdir(parents=True, exist_ok=True)
            local.write_bytes(sample.read(name).replace(b"\r\n", b"\n"))
        (staged / "LICENSE").write_bytes(sample.read("LICENSE"))
        # Keep Git from treating this generated directory as part of the FractureOS checkout.
        environment = os.environ | {"GIT_CEILING_DIRECTORIES": str(temporary)}
        subprocess.run(["git", "apply", "--whitespace=nowarn", str(PATCH)], cwd=staged, env=environment, check=True)
        pairs = (staged / "Source" / "Filters" / "minipairs.h").read_text(encoding="utf-8")
        if 'L"WaveTomTom"' not in pairs or 'MicArray1Miniports' in pairs:
            raise RuntimeError("The render-only patch was not applied to the sample")
        (staged / ".source-revision").write_text(stamp, encoding="ascii", newline="\n")
        shutil.move(staged, output)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repository", type=Path, help="An official Windows-driver-samples Git checkout with the pinned commit")
    parser.add_argument("--output", type=Path, default=HERE / "out" / "source")
    args = parser.parse_args()
    prepare(args.repository.resolve(), args.output.resolve())
    print(args.output.resolve())


if __name__ == "__main__":
    main()
