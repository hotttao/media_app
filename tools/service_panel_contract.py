"""Regenerate the product API contract from idl/app/service_panel.proto."""

from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
IDL = ROOT / "idl"
COMMON = ROOT.parent / "media_infra" / "idl"
PROTOCOL = IDL / "app" / "service_panel.proto"


def main():
    with tempfile.TemporaryDirectory() as directory:
        # The existing application mounts instance-bound Hertz handlers. Check
        # that the IDL also generates Hertz models without adding a second
        # router or copying common Infra models into the application.
        subprocess.run(
            ["hz", "model", "--module", "media_app/internal/hertz_gen",
             "--model_dir", "model", "--idl", str(PROTOCOL),
             "--proto_path", str(IDL), "--proto_path", str(COMMON)],
            cwd=directory, check=True,
        )
        subprocess.run(
            ["protoc", "-I", str(IDL), "-I", str(COMMON),
             "--openapi_out", directory, "--openapi_opt=naming=json,default_response=false",
             str(PROTOCOL)],
            cwd=directory, check=True,
        )
        document = (Path(directory) / "openapi.yaml").read_text()
    # protoc-gen-openapi renders bytes response_body as a JSON wrapper.
    # On the wire this endpoint serves the verified bytes themselves.
    wrapper = """application/json:
                            schema:
                                $ref: '#/components/schemas/Bundle'"""
    if document.count(wrapper) != 1:
        raise SystemExit("Check the generated GetPanelBundle response schema")
    document = document.replace(wrapper, """application/javascript:
                            schema:
                                type: string
                                format: binary""")
    output = ROOT / "app" / "swagger" / "openapi.yaml"
    output.parent.mkdir(exist_ok=True)
    output.write_text(document)


if __name__ == "__main__":
    main()
