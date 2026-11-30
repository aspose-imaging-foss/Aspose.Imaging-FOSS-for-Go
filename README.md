# Aspose.Imaging FOSS for Go

A standard-library-only Go port of the Aspose.Imaging.Foss image header probe. It identifies 14 image formats and reads metadata without decoding pixels. The reference implementation is the C# revision `0f8899ff8372f6fd5b0d374a1c6b532b7c4cf92f`. The module targets Go 1.22 or later.

## Read image metadata

```go
package main

import (
    "context"
    "fmt"
    "log"

    imaging "github.com/aspose-imaging-foss/Aspose.Imaging-FOSS-for-Go"
)

func main() {
    info, err := imaging.ProbeFile(context.Background(), "pages.tif")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(info.Format)
    if info.Width != nil && info.Height != nil {
        fmt.Printf("%d x %d\n", *info.Width, *info.Height)
    }
    if info.FrameCount != nil {
        fmt.Printf("%d pages\n", *info.FrameCount)
    }
}
```

### API

| Input | Detect format | Read metadata | Asynchronous probe |
| --- | --- | --- | --- |
| Byte slice | `DetectFormat(data)` | `ProbeBytes(ctx, data)` | `ProbeAsync(ctx, bytes.NewReader(data))` |
| Reader | `DetectFormatReader(ctx, r)` | `Probe(ctx, r)` | `ProbeAsync(ctx, r)` |
| File path | Open the file and call `DetectFormatReader` | `ProbeFile(ctx, path)` | `ProbeFileAsync(ctx, path)` |

Detection inspects up to 132 bytes. Probing returns `ImageInfo` with a format and optional width, height, bit depth and frame count. An unknown signature yields `Unknown`. A known but truncated header retains any supported fields that can be established. Missing numeric values are `nil`. I/O failures and cancellation return errors.

Seekable input is probed from the beginning. Forward-only readers start at their current position. For formats whose metadata needs bytes beyond the initial header, the general stream implementation can spool the input to a temporary file to bound memory. It removes this file on success, error or cancellation. The caller retains ownership of a supplied reader.

Both asynchronous functions return a buffered channel containing one `Result`, then close the channel. Cancel via the supplied context. A blocking read must return before cancellation completes. Wait for the result before reusing a caller-owned reader.

## Metadata by format

| Format | Fields and interpretation |
| --- | --- |
| PNG / APNG | IHDR dimensions and bit depth. A complete acTL before IDAT supplies the animation count. |
| JPEG | Start-of-frame dimensions, sample precision and one frame. Deferred height is unknown. |
| GIF | Logical screen dimensions and number of complete image descriptors. |
| BMP | OS/2 or later DIB dimensions and bit count. Top-down images report a positive height. |
| WebP | VP8, VP8L or VP8X dimensions. Complete RIFF animations report their ANMF frame count. |
| ICO | First entry dimensions and bit depth, plus the declared directory count. |
| TIFF | First-page dimensions, bits per sample for the first channel and number of pages in the IFD chain. |
| PSD | Image dimensions and per-channel bit depth. |
| EMF / WMF | EMF uses inclusive device bounds. Placeable WMF reports dimensions at 96 DPI. |
| DICOM | Columns, Rows and BitsAllocated for supported implicit or explicit VR encodings. |
| DjVu | Single-page or bundled document dimensions. Complete bundled documents count inline page forms. |
| AVIF / HEIC | Encoded dimensions of the primary item. If the property association cannot be resolved, the largest spatial extent by area supplies the dimensions. |

## Porting stages

1. Define the result model and bounded signature detection. Verify TIFF directory traversal with bytes, files and forward-only input.
2. Port PNG/APNG, JPEG, BMP, PSD, EMF and WMF header metadata.
3. Port GIF, WebP, ICO and DjVu animation, directory and page counts.
4. Port DICOM transfer syntaxes and AVIF/HEIC primary-item selection.
5. Verify context cancellation, asynchronous file and stream probes, error propagation and parity with the C# reference.

## Verification

Run `go test ./...`, `go test -race ./...` and `go vet ./...` from the module directory. Run `go test -fuzz=FuzzProbe -fuzztime=30s` for additional malformed-input coverage.

The regression corpus includes the 19 named samples from the C# robustness suite and 12 additional header edge cases with all five expected metadata fields. It also includes encoded APNG, WebP, AVIF and HEIC files used by the other ports. The test suite needs only the Go toolchain.
