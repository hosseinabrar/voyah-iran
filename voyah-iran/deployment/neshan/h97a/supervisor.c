#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#define INJECTOR "/system/bin/vi-neshan-inject"
#define SELF "/system/bin/vi-neshan-run"
#define SCRIPT "/data/local/tmp/voyahiran-bridge/neshan/direct-navigation.js"
#define PACKAGE "org.rajman.neshan.traffic.tehran.navigator"
static volatile sig_atomic_t stopped;
static void stop(int s) { (void)s; stopped=1; }
static long now(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC,&t); return t.tv_sec; }
static int readfile(const char *p,char *b,size_t n) { int fd=open(p,O_RDONLY|O_CLOEXEC); if(fd<0)return -1; int r=read(fd,b,n-1);close(fd);if(r<0)return -1;b[r]=0;return r; }
static int secure(const char *p,int executable) { struct stat s; return !lstat(p,&s)&&S_ISREG(s.st_mode)&&s.st_uid==0&&!(s.st_mode&0022)&&(!executable||(s.st_mode&0700)==0700); }
static pid_t parse(const char *p) { char *end; errno=0;long v=strtol(p,&end,10);return !errno&&!*end&&v>1&&v<2147483647?(pid_t)v:-1; }
static int own_process(pid_t p) { char path[80],buf[256]; snprintf(path,sizeof(path),"/proc/%d/exe",p); ssize_t n=readlink(path,buf,sizeof(buf)-1);if(n<0)return 0;buf[n]=0;if(n>10&&!strcmp(buf+n-10," (deleted)"))buf[n-10]=0;if(strcmp(buf,SELF)&&strcmp(buf,INJECTOR))return 0;snprintf(path,sizeof(path),"/proc/%d/attr/current",p);return readfile(path,buf,sizeof(buf))>0&&!strcmp(buf,"u:r:vi_neshan:s0"); }
static int sendall(int fd,const char *b,size_t n) { while(n){ssize_t w=write(fd,b,n);if(w<0){if(errno==EINTR)continue;return -1;}b+=w;n-=w;}return 0; }
int main(int argc,char **argv) {
 if(getuid()!=0)return 70;
 if(argc==3&&!strcmp(argv[1],"--stop")) {pid_t p=parse(argv[2]);if(p<0||!own_process(p))return 71;return kill(p,SIGTERM)?72:0;}
 if(argc!=2)return 73;
 pid_t target=parse(argv[1]);char path[80],buf[4096];snprintf(path,sizeof(path),"/proc/%d/cmdline",target);
 if(target<0||readfile(path,buf,sizeof(buf))<0||strcmp(buf,PACKAGE)||!secure(INJECTOR,1)||!secure(SCRIPT,0))return 74;
 signal(SIGCHLD,SIG_DFL);signal(SIGTERM,stop);signal(SIGINT,stop);signal(SIGHUP,stop);signal(SIGPIPE,SIG_IGN);
 pid_t parent=getppid();if(prctl(PR_SET_PDEATHSIG,SIGTERM)||getppid()!=parent)return 75;
 int fds[2];if(pipe2(fds,O_CLOEXEC))return 76;
 pid_t child=fork();if(child<0)return 77;
 if(!child){close(fds[1]);if(prctl(PR_SET_PDEATHSIG,SIGKILL)||getppid()==1)_exit(78);if(dup2(fds[0],0)<0)_exit(79);close(fds[0]);execl(INJECTOR,INJECTOR,"-p",argv[1],"-s",SCRIPT,"-i",(char*)0);_exit(80);}
 close(fds[0]);long last=now();int status=0;
 while(!stopped&&now()-last<15) {
  pid_t r=waitpid(child,&status,WNOHANG);if(r<0&&errno==ECHILD){close(fds[1]);return 82;}if(r==child){close(fds[1]);return WIFEXITED(status)?WEXITSTATUS(status):81;}
  struct pollfd p={.fd=0,.events=POLLIN};int ready=poll(&p,1,250);if(ready<0&&errno!=EINTR)break;
  if(ready>0&&(p.revents&(POLLIN|POLLHUP|POLLERR))){ssize_t n=read(0,buf,sizeof(buf));if(n<=0)break;if(sendall(fds[1],buf,n))break;last=now();}
 }
 sendall(fds[1],"disable\n",8);close(fds[1]);usleep(150000);kill(child,SIGTERM);
 for(int i=0;i<20;i++){if(waitpid(child,&status,WNOHANG)==child)return 0;usleep(100000);}
 kill(child,SIGKILL);while(waitpid(child,&status,0)<0&&errno==EINTR){}return 0;
}
