#include <stdio.h>
int main(void) {
    double state = 0.0, sum = 0.0, next = 0.25;
    for (int i = 0; i < 2000000; ++i) {
        state = state * 0.5 + next;
        sum += state;
        next = 1.0 - next;
    }
    printf("%f %f\n", state, sum);
    return 0;
}
