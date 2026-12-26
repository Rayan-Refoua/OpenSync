"""Read-only comparison with a separately installed PolySync checkout."""
import sys
import time
from pathlib import Path
from tempfile import TemporaryDirectory

from polysync import audio, compute_sync

def compare(ref, query):
    with TemporaryDirectory() as folder:
        arrays = []
        for i, source in enumerate((ref, query)):
            pcm = Path(folder) / f"{i}.pcm"
            audio.extract_pcm(source, pcm, 8000, stream=0)
            arrays.append(audio.read_pcm(pcm))
        start = time.perf_counter()
        result = compute_sync(*arrays, *(len(a) / 8000 for a in arrays), partial=True)
        print(query.name, result, round(time.perf_counter()-start, 3), "s excluding decode")

if __name__ == "__main__":
    compare(*map(Path, sys.argv[1:]))
