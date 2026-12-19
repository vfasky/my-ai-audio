#include "bridge_darwin.h"

#include <dlfcn.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "sherpa_c_api.h"

typedef const SherpaOnnxOnlineRecognizer *(*fn_create_recognizer_t)(
    const SherpaOnnxOnlineRecognizerConfig *);
typedef void (*fn_destroy_recognizer_t)(const SherpaOnnxOnlineRecognizer *);
typedef const SherpaOnnxOnlineStream *(*fn_create_stream_t)(
    const SherpaOnnxOnlineRecognizer *);
typedef const SherpaOnnxOnlineStream *(*fn_create_stream_hotwords_t)(
    const SherpaOnnxOnlineRecognizer *, const char *);
typedef void (*fn_destroy_stream_t)(const SherpaOnnxOnlineStream *);
typedef void (*fn_accept_waveform_t)(
    const SherpaOnnxOnlineStream *, int32_t, const float *, int32_t);
typedef int32_t (*fn_is_ready_t)(
    const SherpaOnnxOnlineRecognizer *, const SherpaOnnxOnlineStream *);
typedef void (*fn_decode_stream_t)(
    const SherpaOnnxOnlineRecognizer *, const SherpaOnnxOnlineStream *);
typedef const SherpaOnnxOnlineRecognizerResult *(*fn_get_result_t)(
    const SherpaOnnxOnlineRecognizer *, const SherpaOnnxOnlineStream *);
typedef void (*fn_destroy_result_t)(const SherpaOnnxOnlineRecognizerResult *);
typedef void (*fn_input_finished_t)(const SherpaOnnxOnlineStream *);

static struct {
  pthread_mutex_t mu;
  int loaded;
  void *ort_handle;
  void *sherpa_handle;
  fn_create_recognizer_t create_recognizer;
  fn_destroy_recognizer_t destroy_recognizer;
  fn_create_stream_t create_stream;
  fn_create_stream_hotwords_t create_stream_hotwords;
  fn_destroy_stream_t destroy_stream;
  fn_accept_waveform_t accept_waveform;
  fn_is_ready_t is_ready;
  fn_decode_stream_t decode_stream;
  fn_get_result_t get_result;
  fn_destroy_result_t destroy_result;
  fn_input_finished_t input_finished;
} g_api = {PTHREAD_MUTEX_INITIALIZER, 0};

static int resolve_symbol(void *handle, const char *name, void **out,
                          char *err_buf, size_t err_len) {
  dlerror();
  void *sym = dlsym(handle, name);
  const char *err = dlerror();
  if (!sym || err) {
    if (err_buf && err_len > 0) {
      snprintf(err_buf, err_len, "missing symbol %s: %s", name,
               err ? err : "null");
    }
    return -1;
  }
  *out = sym;
  return 0;
}

int xasr_bridge_load(const char *lib_dir, char *err_buf, size_t err_len) {
  pthread_mutex_lock(&g_api.mu);
  if (g_api.loaded) {
    pthread_mutex_unlock(&g_api.mu);
    return 0;
  }
  if (!lib_dir || lib_dir[0] == '\0') {
    if (err_buf && err_len > 0) {
      snprintf(err_buf, err_len, "empty sherpa library directory");
    }
    pthread_mutex_unlock(&g_api.mu);
    return -1;
  }

  char ort_path[2048];
  char sherpa_path[2048];
  snprintf(ort_path, sizeof(ort_path), "%s/libonnxruntime.dylib", lib_dir);
  snprintf(sherpa_path, sizeof(sherpa_path), "%s/libsherpa-onnx-c-api.dylib",
           lib_dir);

  dlerror();
  void *ort = dlopen(ort_path, RTLD_NOW | RTLD_LOCAL);
  if (!ort) {
    const char *e = dlerror();
    if (err_buf && err_len > 0) {
      snprintf(err_buf, err_len, "dlopen libonnxruntime.dylib failed: %s",
               e ? e : "unknown");
    }
    pthread_mutex_unlock(&g_api.mu);
    return -1;
  }

  dlerror();
  void *sh = dlopen(sherpa_path, RTLD_NOW | RTLD_LOCAL);
  if (!sh) {
    const char *e = dlerror();
    if (err_buf && err_len > 0) {
      snprintf(err_buf, err_len, "dlopen libsherpa-onnx-c-api.dylib failed: %s",
               e ? e : "unknown");
    }
    dlclose(ort);
    pthread_mutex_unlock(&g_api.mu);
    return -1;
  }

  if (resolve_symbol(sh, "SherpaOnnxCreateOnlineRecognizer",
                     (void **)&g_api.create_recognizer, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxDestroyOnlineRecognizer",
                     (void **)&g_api.destroy_recognizer, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxCreateOnlineStream",
                     (void **)&g_api.create_stream, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxCreateOnlineStreamWithHotwords",
                     (void **)&g_api.create_stream_hotwords, err_buf,
                     err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxDestroyOnlineStream",
                     (void **)&g_api.destroy_stream, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxOnlineStreamAcceptWaveform",
                     (void **)&g_api.accept_waveform, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxIsOnlineStreamReady",
                     (void **)&g_api.is_ready, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxDecodeOnlineStream",
                     (void **)&g_api.decode_stream, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxGetOnlineStreamResult",
                     (void **)&g_api.get_result, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxDestroyOnlineRecognizerResult",
                     (void **)&g_api.destroy_result, err_buf, err_len) != 0 ||
      resolve_symbol(sh, "SherpaOnnxOnlineStreamInputFinished",
                     (void **)&g_api.input_finished, err_buf, err_len) != 0) {
    dlclose(sh);
    dlclose(ort);
    pthread_mutex_unlock(&g_api.mu);
    return -1;
  }

  g_api.ort_handle = ort;
  g_api.sherpa_handle = sh;
  g_api.loaded = 1;
  pthread_mutex_unlock(&g_api.mu);
  return 0;
}

void *xasr_create_recognizer(const char *encoder,
                             const char *decoder,
                             const char *joiner,
                             const char *tokens,
                             const char *bpe_vocab,
                             int32_t num_threads,
                             float hotwords_score) {
  if (!g_api.loaded) {
    return NULL;
  }

  SherpaOnnxOnlineRecognizerConfig config;
  memset(&config, 0, sizeof(config));

  config.feat_config.sample_rate = 16000;
  config.feat_config.feature_dim = 80;

  config.model_config.transducer.encoder = encoder;
  config.model_config.transducer.decoder = decoder;
  config.model_config.transducer.joiner = joiner;
  config.model_config.tokens = tokens;
  config.model_config.num_threads = num_threads > 0 ? num_threads : 2;
  config.model_config.provider = "cpu";
  config.model_config.debug = 0;
  config.model_config.model_type = "zipformer2";

  if (bpe_vocab && bpe_vocab[0] != '\0') {
    config.model_config.modeling_unit = "bpe";
    config.model_config.bpe_vocab = bpe_vocab;
    config.decoding_method = "modified_beam_search";
    config.max_active_paths = 4;
    config.hotwords_score = hotwords_score > 0 ? hotwords_score : 3.0f;
  } else {
    config.model_config.modeling_unit = "cjkchar";
    config.decoding_method = "greedy_search";
    config.max_active_paths = 4;
  }
  config.enable_endpoint = 0;

  return (void *)g_api.create_recognizer(&config);
}

void xasr_destroy_recognizer(void *recognizer) {
  if (g_api.loaded && recognizer) {
    g_api.destroy_recognizer((const SherpaOnnxOnlineRecognizer *)recognizer);
  }
}

void *xasr_create_stream(void *recognizer, const char *hotwords) {
  if (!g_api.loaded || !recognizer) {
    return NULL;
  }
  const SherpaOnnxOnlineRecognizer *rec =
      (const SherpaOnnxOnlineRecognizer *)recognizer;
  if (hotwords && hotwords[0] != '\0') {
    return (void *)g_api.create_stream_hotwords(rec, hotwords);
  }
  return (void *)g_api.create_stream(rec);
}

void xasr_destroy_stream(void *stream) {
  if (g_api.loaded && stream) {
    g_api.destroy_stream((const SherpaOnnxOnlineStream *)stream);
  }
}

static char *copy_current_text(const SherpaOnnxOnlineRecognizer *rec,
                               const SherpaOnnxOnlineStream *st) {
  const SherpaOnnxOnlineRecognizerResult *res = g_api.get_result(rec, st);
  const char *txt = (res && res->text) ? res->text : "";
  char *dup = strdup(txt);
  if (res) {
    g_api.destroy_result(res);
  }
  return dup;
}

char *xasr_accept_and_decode(void *recognizer,
                             void *stream,
                             int32_t sample_rate,
                             const float *samples,
                             int32_t num_samples) {
  if (!g_api.loaded || !recognizer || !stream) {
    return strdup("");
  }
  const SherpaOnnxOnlineRecognizer *rec =
      (const SherpaOnnxOnlineRecognizer *)recognizer;
  const SherpaOnnxOnlineStream *st = (const SherpaOnnxOnlineStream *)stream;

  if (samples && num_samples > 0) {
    g_api.accept_waveform(st, sample_rate, samples, num_samples);
  }
  while (g_api.is_ready(rec, st)) {
    g_api.decode_stream(rec, st);
  }
  return copy_current_text(rec, st);
}

char *xasr_finalize_stream(void *recognizer,
                           void *stream,
                           int32_t sample_rate,
                           int32_t tail_samples) {
  if (!g_api.loaded || !recognizer || !stream) {
    return strdup("");
  }
  const SherpaOnnxOnlineRecognizer *rec =
      (const SherpaOnnxOnlineRecognizer *)recognizer;
  const SherpaOnnxOnlineStream *st = (const SherpaOnnxOnlineStream *)stream;

  float zeros[4096];
  memset(zeros, 0, sizeof(zeros));
  int32_t remaining = tail_samples;
  while (remaining > 0) {
    int32_t step = remaining > 4096 ? 4096 : remaining;
    g_api.accept_waveform(st, sample_rate, zeros, step);
    remaining -= step;
  }
  g_api.input_finished(st);
  while (g_api.is_ready(rec, st)) {
    g_api.decode_stream(rec, st);
  }
  return copy_current_text(rec, st);
}
