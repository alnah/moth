import json
import sys

from trafilatura import extract

request = json.loads(sys.stdin.buffer.read().decode("utf-8"))
result = extract(
    request["html"],
    url=request["url"],
    output_format="json",
    with_metadata=True,
    include_comments=False,
    include_tables=True,
    include_links=False,
    include_images=False,
)
if result is None:
    output = "null\n"
else:
    output = result + "\n"
sys.stdout.buffer.write(output.encode("utf-8"))
