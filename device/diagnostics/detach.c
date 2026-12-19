/* Launch a temporary shell helper independently of the Telnet session. */
#include <fcntl.h>
#include <sys/types.h>
#include <unistd.h>

int main(int argc, char **argv)
{
    int fd;
    pid_t pid;
    if (argc != 3) return 2;
    pid = fork();
    if (pid < 0) return 1;
    if (pid) return 0;
    if (setsid() < 0) _exit(1);
    pid = fork();
    if (pid < 0) _exit(1);
    if (pid) _exit(0);
    fd = open("/dev/null", O_RDWR);
    if (fd < 0) _exit(1);
    if (dup2(fd, 0) < 0 || dup2(fd, 1) < 0 || dup2(fd, 2) < 0) _exit(1);
    if (fd > 2) close(fd);
    execl("/bin/sh", "sh", argv[1], argv[2], (char *)0);
    _exit(1);
}
