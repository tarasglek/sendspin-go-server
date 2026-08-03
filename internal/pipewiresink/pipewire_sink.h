#ifndef SENDSPIN_PIPEWIRE_SINK_H
#define SENDSPIN_PIPEWIRE_SINK_H

#include <stddef.h>
#include <stdint.h>

typedef struct ss_pw_sink ss_pw_sink;

ss_pw_sink *ss_pw_sink_open(const char *name, int64_t latency_ns, char *error, size_t error_size);
int32_t ss_pw_sink_read(ss_pw_sink *sink, uint8_t *data, uint32_t size);
uint64_t ss_pw_sink_overruns(ss_pw_sink *sink);
void ss_pw_sink_close(ss_pw_sink *sink);

#endif
