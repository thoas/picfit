#!/usr/bin/env python3
"""Benchmarks picfit against imgproxy, see "Benchmark" in the README.

    docker build -t picfit:bench .
    python3 benchmark/run.py --picfit-image picfit:bench

Linux only: the servers run in Docker on the host network, their CPU time and
memory are read from /proc (run as root, or as a user who can read the
containers' /proc entries). It needs Go, to build the load generator, and,
to generate the source images, Pillow and numpy.

Both servers get the same CPUs (--cpus) and run one at a time; the load
generator and the source file server run on another CPU (--load-cpu).
"""

import argparse
import json
import os
import shutil
import subprocess
import sys
import threading
import time
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
SOURCES = "127.0.0.1:8090"

# name, source, picfit query, imgproxy processing options, imgproxy extension
SCENARIOS = [
    ("jpg24mp_resize800", "large.jpg", "op=resize&w=800", "rs:fit:800:0", "jpg"),
    ("jpg24mp_thumb300", "large.jpg", "op=thumbnail&w=300&h=300", "rs:fill:300:300/g:ce", "jpg"),
    ("jpg24mp_webp800", "large.jpg", "op=resize&w=800&fmt=webp", "rs:fit:800:0", "webp"),
    ("jpg24mp_avif800", "large.jpg", "op=resize&w=800&fmt=avif", "rs:fit:800:0", "avif"),
    ("jpg2mp_resize400", "medium.jpg", "op=resize&w=400", "rs:fit:400:0", "jpg"),
    ("jpg2mp_smart300", "medium.jpg", "op=thumbnail&w=300&h=300&gravity=smart", "rs:fill:300:300/g:sm", "jpg"),
    ("png_alpha_resize500", "alpha.png", "op=resize&w=500", "rs:fit:500:0", "png"),
    ("webp_resize600", "source.webp", "op=resize&w=600", "rs:fit:600:0", "webp"),
    ("gif_anim_resize200", "anim.gif", "op=resize&w=200", "rs:fit:200:0", "gif"),
]

# the same output quality as picfit.json, every frame of the animated GIF
IMGPROXY_ENV = {
    "IMGPROXY_BIND": ":8080",
    "IMGPROXY_ALLOW_LOOPBACK_SOURCE_ADDRESSES": "true",
    "IMGPROXY_QUALITY": "80",
    "IMGPROXY_FORMAT_QUALITY": "jpeg=80,webp=80,avif=80",
    "IMGPROXY_MAX_ANIMATION_FRAMES": "200",
    "IMGPROXY_MAX_SRC_RESOLUTION": "50",
    "IMGPROXY_LOG_LEVEL": "error",
}


def url_template(server, scenario):
    _, src, query, options, ext = scenario
    if server == "picfit":
        return f"http://127.0.0.1:3001/display?url={{SRCQ}}&{query}"
    return f"http://127.0.0.1:8080/insecure/{options}/plain/{{SRCQ}}@{ext}"


def prepare_images(directory):
    os.makedirs(directory, exist_ok=True)
    if not os.path.exists(os.path.join(directory, "large.jpg")):
        print("generating the source images...", file=sys.stderr)
        subprocess.run([sys.executable, os.path.join(HERE, "images.py"), directory], check=True)
    shutil.copyfile(os.path.join(ROOT, "tests", "fixtures", "giphy.gif"), os.path.join(directory, "anim.gif"))


def build_load(binary):
    subprocess.run(["go", "build", "-o", binary, "./benchmark/load"], cwd=ROOT, check=True)


def start_server(name, image, cpus, args):
    subprocess.run(["docker", "rm", "-f", name], capture_output=True)
    subprocess.run(["docker", "run", "-d", "--name", name, "--network=host", f"--cpuset-cpus={cpus}",
                    *args, image], check=True, capture_output=True)


def wait_ready(url):
    for _ in range(60):
        try:
            with urllib.request.urlopen(url, timeout=2):
                return
        except OSError:
            time.sleep(0.5)
    raise RuntimeError(f"{url} is not ready")


def pid(name):
    return subprocess.check_output(["docker", "inspect", "-f", "{{.State.Pid}}", name]).decode().strip()


def cpu_seconds(p):
    fields = open(f"/proc/{p}/stat").read().rsplit(")", 1)[1].split()
    return (int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK")  # utime + stime


def rss_mb(p):
    for line in open(f"/proc/{p}/status"):
        if line.startswith("VmRSS"):
            return int(line.split()[1]) / 1024
    return 0


def load(binary, cpu, template, src, concurrency, duration):
    out = subprocess.run(["taskset", "-c", cpu, binary, "-u", template, "-src", src,
                          "-c", str(concurrency), "-d", duration],
                         capture_output=True, text=True, check=True).stdout
    return json.loads(out)


def measure(binary, cpu, server, scenario, concurrency, duration):
    p = pid(server)
    src = f"http://{SOURCES}/{scenario[1]}"
    template = url_template(server, scenario)
    peak, done = [0.0], threading.Event()

    def poll():
        while not done.is_set():
            peak[0] = max(peak[0], rss_mb(p))
            time.sleep(0.2)

    poller = threading.Thread(target=poll)
    poller.start()
    before = cpu_seconds(p)
    result = load(binary, cpu, template, src, concurrency, duration)
    used = cpu_seconds(p) - before
    done.set()
    poller.join()
    result.update(scenario=scenario[0], server=server, conc=concurrency,
                  cpu_ms_per_req=round(used / max(result["requests"], 1) * 1000, 1),
                  peak_rss_mb=round(peak[0]))
    return result


def table(results, concurrencies):
    by = {(r["scenario"], r["server"], r["conc"]): r for r in results}
    lines = ["| Scenario | Concurrency | picfit req/s | imgproxy req/s | Ratio | picfit CPU/req | imgproxy CPU/req "
             "| picfit p95 | imgproxy p95 | picfit peak RSS | imgproxy peak RSS | picfit size | imgproxy size |",
             "|---|---|---|---|---|---|---|---|---|---|---|---|---|"]
    for scenario in SCENARIOS:
        for c in concurrencies:
            p, i = by.get((scenario[0], "picfit", c)), by.get((scenario[0], "imgproxy", c))
            if not p or not i:
                continue
            lines.append(
                f"| {scenario[0]} | {c} | {p['rps']:.1f} | {i['rps']:.1f} | {p['rps'] / max(i['rps'], 1e-9):.2f} "
                f"| {p['cpu_ms_per_req']:.0f} ms | {i['cpu_ms_per_req']:.0f} ms "
                f"| {p['p95'] * 1000:.0f} ms | {i['p95'] * 1000:.0f} ms "
                f"| {p['peak_rss_mb']} MB | {i['peak_rss_mb']} MB "
                f"| {p['avg_bytes'] / 1000:.1f} kB | {i['avg_bytes'] / 1000:.1f} kB |")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--picfit-image", default="picfit:bench")
    parser.add_argument("--imgproxy-image", default="ghcr.io/imgproxy/imgproxy:latest")
    parser.add_argument("--cpus", default="0-2", help="CPUs of the servers (docker --cpuset-cpus)")
    parser.add_argument("--load-cpu", default="3", help="CPU of the load generator and the source server")
    parser.add_argument("--duration", default="15s", help="duration of each measure")
    parser.add_argument("--concurrency", default="1,8", help="concurrent requests, comma-separated")
    parser.add_argument("--images", default=os.path.join(HERE, "images"))
    parser.add_argument("--out", default=os.path.join(HERE, "results.json"))
    parser.add_argument("scenarios", nargs="*", help="scenarios to run, all by default")
    args = parser.parse_args()
    concurrencies = [int(c) for c in args.concurrency.split(",")]
    scenarios = [s for s in SCENARIOS if not args.scenarios or s[0] in args.scenarios]

    prepare_images(args.images)
    binary = os.path.join(HERE, "bin", "load")
    build_load(binary)
    sources = subprocess.Popen(["taskset", "-c", args.load_cpu, binary, "-serve", args.images, "-addr", SOURCES])
    results = []
    try:
        start_server("picfit", args.picfit_image, args.cpus,
                     ["-v", f"{os.path.join(HERE, 'picfit.json')}:/picfit.json:ro",
                      "-e", "PICFIT_CONFIG_PATH=/picfit.json"])
        start_server("imgproxy", args.imgproxy_image, args.cpus,
                     [arg for k, v in IMGPROXY_ENV.items() for arg in ("-e", f"{k}={v}")])
        wait_ready("http://127.0.0.1:3001/healthcheck")
        wait_ready("http://127.0.0.1:8080/health")
        wait_ready(f"http://{SOURCES}/large.jpg")

        for scenario in scenarios:
            for server in ("picfit", "imgproxy"):
                # warm-up: libvips caches, Go and glibc heaps
                load(binary, args.load_cpu, url_template(server, scenario),
                     f"http://{SOURCES}/{scenario[1]}", 4, "3s")
                for c in concurrencies:
                    r = measure(binary, args.load_cpu, server, scenario, c, args.duration)
                    print(json.dumps(r), file=sys.stderr, flush=True)
                    results.append(r)
    finally:
        sources.terminate()
        subprocess.run(["docker", "rm", "-f", "picfit", "imgproxy"], capture_output=True)

    with open(args.out, "w") as f:
        json.dump(results, f, indent=1)
    print(table(results, concurrencies))


if __name__ == "__main__":
    main()
