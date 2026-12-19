#ifndef GOVOICE_XASR_BRIDGE_DARWIN_H_
#define GOVOICE_XASR_BRIDGE_DARWIN_H_

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

int xasr_bridge_load(const char *lib_dir, char *err_buf, size_t err_len);

void *xasr_create_recognizer(const char *encoder,
                             const char *decoder,
                             const char *joiner,
                             const char *tokens,
                             const char *bpe_vocab,
                             int32_t num_threads,
                             float hotwords_score);

void xasr_destroy_recognizer(void *recognizer);

void *xasr_create_stream(void *recognizer, const char *hotwords);

void xasr_destroy_stream(void *stream);

char *xasr_accept_and_decode(void *recognizer,
                             void *stream,
                             int32_t sample_rate,
                             const float *samples,
                             int32_t num_samples);

char *xasr_finalize_stream(void *recognizer,
                           void *stream,
                           int32_t sample_rate,
                           int32_t tail_samples);

#ifdef __cplusplus
}
#endif

#endif  // GOVOICE_XASR_BRIDGE_DARWIN_H_
