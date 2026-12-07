#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

int main(void) {
    const int width = 32768;
    int64_t *data = calloc((size_t)width, sizeof(*data));
    if (data == NULL)
        return 1;
    int index = 0;
    int64_t acc = 0;
    for (int i = 0; i < 2097152; ++i) {
        const int64_t next = data[index] + 3;
        data[index] = next;
        acc += next;
        index += 8191;
        if (index >= width)
            index -= width;
    }
    printf("%" PRId64 "\n", acc);
    free(data);
    return 0;
}
