# svcontract with a matched open-source formal toolchain. The pinned versions are
# the ones the demo was proved with (Yosys 0.33 family).
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /out/svcontract ./cmd/svcontract

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      python3 python3-venv yosys z3 \
    && rm -rf /var/lib/apt/lists/*
ENV PATH=/opt/formal/bin:$PATH YOWASP_CACHE_DIR=/opt/yowasp-cache
# - The sed line fixes this SymbiYosys, which never exits after a proof task runs
#   out of time: the stopped process kept its job slot.
# - `sby` starts SymbiYosys with the matching tools, so svcontract needs no flags.
# - Running the tools once fills their cache, so a new container starts fast.
RUN python3 -m venv /opt/formal \
    && pip install --no-cache-dir yowasp-yosys==0.33.0.0.post574 z3-solver \
    && sed -i 's/^        self\.terminated = True$/&\n        if self.job_lease:\n            self.job_lease.done()\n            self.job_lease = None/' \
      /opt/formal/lib/python3*/site-packages/yowasp_yosys/share/python3/sby_core.py \
    && printf '#!/bin/sh\nexec yowasp-sby --yosys yowasp-yosys --smtbmc yowasp-yosys-smtbmc --abc /usr/bin/yosys-abc "$@"\n' > /usr/local/bin/sby \
    && chmod +x /usr/local/bin/sby \
    && yowasp-yosys -V && yowasp-yosys-smtbmc --help >/dev/null \
    && chmod -R a+rX /opt/yowasp-cache
COPY --from=build /out/svcontract /usr/local/bin/svcontract
COPY examples /examples
WORKDIR /work
ENTRYPOINT ["svcontract"]
CMD ["help"]
# Example:
#   docker run --rm -v $PWD:/work IMAGE compile .
