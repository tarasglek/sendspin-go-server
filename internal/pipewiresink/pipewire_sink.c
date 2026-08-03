#include "pipewire_sink.h"

#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include <pipewire/pipewire.h>
#include <spa/param/audio/format-utils.h>
#include <spa/param/audio/raw.h>
#include <spa/param/latency-utils.h>
#include <spa/utils/result.h>
#include <spa/utils/ringbuffer.h>

#define RING_SIZE (4u * 1024u * 1024u)

struct ss_pw_sink {
  struct pw_thread_loop *loop;
  struct pw_context *context;
  struct pw_core *core;
  struct pw_stream *stream;
  struct spa_hook listener;
  struct spa_ringbuffer ring;
  uint8_t *ring_data;
  uint64_t overruns;
};

static void sink_process(void *data) {
  struct ss_pw_sink *sink = data;
  struct pw_buffer *buffer;
  struct spa_data *spa_data;
  uint32_t offset, size, index;
  int32_t filled;

  buffer = pw_stream_dequeue_buffer(sink->stream);
  if (buffer == NULL)
    return;

  spa_data = &buffer->buffer->datas[0];
  if (spa_data->data != NULL && spa_data->chunk != NULL) {
    offset = SPA_MIN(spa_data->chunk->offset, spa_data->maxsize);
    size = SPA_MIN(spa_data->chunk->size, spa_data->maxsize - offset);
    size -= size % 4u;
    filled = spa_ringbuffer_get_write_index(&sink->ring, &index);
    if (size > 0 && filled >= 0 && (uint32_t) filled + size <= RING_SIZE) {
      spa_ringbuffer_write_data(&sink->ring, sink->ring_data, RING_SIZE,
                                index % RING_SIZE,
                                SPA_PTROFF(spa_data->data, offset, void), size);
      spa_ringbuffer_write_update(&sink->ring, index + size);
    } else if (size > 0) {
      __atomic_add_fetch(&sink->overruns, 1, __ATOMIC_RELAXED);
    }
  }

  pw_stream_queue_buffer(sink->stream, buffer);
}

static const struct pw_stream_events stream_events = {
  PW_VERSION_STREAM_EVENTS,
  .process = sink_process,
};

ss_pw_sink *ss_pw_sink_open(const char *name, int64_t latency_ns,
                            char *error, size_t error_size) {
  struct ss_pw_sink *sink = NULL;
  struct pw_properties *props = NULL;
  struct spa_audio_info_raw format = {0};
  struct spa_process_latency_info latency = {0};
  struct spa_pod_builder builder;
  const struct spa_pod *params[2];
  uint8_t pod_buffer[1024];
  int result;

  pw_init(NULL, NULL);
  sink = calloc(1, sizeof(*sink));
  if (sink == NULL)
    goto fail_errno;
  sink->ring_data = malloc(RING_SIZE);
  if (sink->ring_data == NULL)
    goto fail_errno;
  spa_ringbuffer_init(&sink->ring);

  sink->loop = pw_thread_loop_new("sendspin-pipewire", NULL);
  if (sink->loop == NULL)
    goto fail_errno;
  sink->context = pw_context_new(pw_thread_loop_get_loop(sink->loop), NULL, 0);
  if (sink->context == NULL)
    goto fail_errno;
  sink->core = pw_context_connect(sink->context, NULL, 0);
  if (sink->core == NULL)
    goto fail_errno;

  props = pw_properties_new(
      PW_KEY_NODE_NAME, name,
      PW_KEY_NODE_DESCRIPTION, "PipeWire Sendspin Native",
      PW_KEY_MEDIA_TYPE, "Audio",
      PW_KEY_MEDIA_CATEGORY, "Playback",
      PW_KEY_MEDIA_CLASS, "Audio/Sink",
      PW_KEY_AUDIO_FORMAT, "S16LE",
      PW_KEY_AUDIO_RATE, "48000",
      PW_KEY_AUDIO_CHANNELS, "2",
      SPA_KEY_AUDIO_POSITION, "[ FL FR ]",
      PW_KEY_NODE_VIRTUAL, "true",
      PW_KEY_NODE_ALWAYS_PROCESS, "true",
      NULL);
  if (props == NULL)
    goto fail_errno;

  sink->stream = pw_stream_new(sink->core, "PipeWire Sendspin Native", props);
  props = NULL;
  if (sink->stream == NULL)
    goto fail_errno;
  pw_stream_add_listener(sink->stream, &sink->listener, &stream_events, sink);

  format.format = SPA_AUDIO_FORMAT_S16_LE;
  format.rate = 48000;
  format.channels = 2;
  format.position[0] = SPA_AUDIO_CHANNEL_FL;
  format.position[1] = SPA_AUDIO_CHANNEL_FR;
  latency.ns = latency_ns;

  spa_pod_builder_init(&builder, pod_buffer, sizeof(pod_buffer));
  params[0] = spa_format_audio_raw_build(&builder, SPA_PARAM_EnumFormat, &format);
  params[1] = spa_process_latency_build(&builder, SPA_PARAM_ProcessLatency, &latency);

  result = pw_stream_connect(sink->stream, PW_DIRECTION_INPUT, PW_ID_ANY,
      PW_STREAM_FLAG_AUTOCONNECT | PW_STREAM_FLAG_MAP_BUFFERS |
      PW_STREAM_FLAG_RT_PROCESS, params, 2);
  if (result < 0) {
    snprintf(error, error_size, "pw_stream_connect: %s", spa_strerror(result));
    goto fail;
  }
  result = pw_thread_loop_start(sink->loop);
  if (result < 0) {
    snprintf(error, error_size, "pw_thread_loop_start: %s", spa_strerror(result));
    goto fail;
  }
  return sink;

fail_errno:
  snprintf(error, error_size, "%s", strerror(errno));
fail:
  pw_properties_free(props);
  ss_pw_sink_close(sink);
  return NULL;
}

int32_t ss_pw_sink_read(ss_pw_sink *sink, uint8_t *data, uint32_t size) {
  uint32_t index;
  int32_t available;
  if (sink == NULL || data == NULL || size == 0)
    return -EINVAL;
  available = spa_ringbuffer_get_read_index(&sink->ring, &index);
  if (available <= 0)
    return 0;
  if ((uint32_t) available > RING_SIZE) {
    spa_ringbuffer_read_update(&sink->ring, index + available);
    return 0;
  }
  if (size > (uint32_t) available)
    size = (uint32_t) available;
  size -= size % 4u;
  spa_ringbuffer_read_data(&sink->ring, sink->ring_data, RING_SIZE,
                           index % RING_SIZE, data, size);
  spa_ringbuffer_read_update(&sink->ring, index + size);
  return (int32_t) size;
}

uint64_t ss_pw_sink_overruns(ss_pw_sink *sink) {
  return sink == NULL ? 0 : __atomic_load_n(&sink->overruns, __ATOMIC_RELAXED);
}

void ss_pw_sink_close(ss_pw_sink *sink) {
  if (sink == NULL)
    return;
  if (sink->loop != NULL)
    pw_thread_loop_stop(sink->loop);
  if (sink->stream != NULL)
    pw_stream_destroy(sink->stream);
  if (sink->core != NULL)
    pw_core_disconnect(sink->core);
  if (sink->context != NULL)
    pw_context_destroy(sink->context);
  if (sink->loop != NULL)
    pw_thread_loop_destroy(sink->loop);
  free(sink->ring_data);
  free(sink);
}
