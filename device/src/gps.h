/* OpenTom Global Locate helper. Coordinates stay in this process and on screen. */
#include <dirent.h>
#define GPS_PIPE "/var/run/gpspipe"
#define GPS_DEVICE "/dev/gpsdata"
#define GPS_HELPER "/mnt/sdcard/opentom/bin/gltt"
#define GPS_RUNTIME "/var/run/gl"

typedef struct { double latitude,longitude,at; int utc,day; } GpsFix;
static GpsFix gps_fix;
static int gps_fd=-1,gps_owned_pipe,gps_owned_link,gps_owned_runtime;
static int gps_wanted,gps_valid;
static pid_t gps_pid=-1;
static double gps_stop_by;
static const char *gps_status="Waiting for GPS fix...";
static char gps_line[128];
static size_t gps_used;

static int gps_decimal(const char *value,int digits){
 int i,result=0;
 for(i=0;i<digits;i++){if(value[i]<'0'||value[i]>'9')return -1;result=result*10+value[i]-'0';}
 return result;
}
static int gps_coord(const char *s,const char *direction,int limit,double *out){
 int whole=limit==90?4:5,i,degree;
 double minutes,decimal=0.1;
 char positive=limit==90?'N':'E',negative=limit==90?'S':'W';
 size_t n=strlen(s);
 if(strlen(direction)!=1||(direction[0]!=positive&&direction[0]!=negative)||
    n<(size_t)whole||gps_decimal(s,whole)<0)return 0;
 degree=gps_decimal(s,whole-2);minutes=gps_decimal(s+whole-2,2);
 if(n>(size_t)whole){
  if(s[whole]!='.'||!s[whole+1])return 0;
  for(i=whole+1;s[i];i++){
   if(s[i]<'0'||s[i]>'9')return 0;
   minutes+=(s[i]-'0')*decimal;decimal*=0.1;
  }
 }
 if(minutes>=60||degree>limit||(degree==limit&&minutes!=0))return 0;
 *out=(degree+minutes/60.0)*(direction[0]==negative?-1:1);
 return 1;
}
/* Accept only checksum-verified RMC sentences with an active fix. */
static void gps_sentence(char *line,double now){
 char *checksum,*fields[10],*rest,*p;
 int i,high,low,hh,mm,ss,day;
 unsigned int xor=0;
 GpsFix next;
 if(strncmp(line,"$GPRMC,",7)&&strncmp(line,"$GNRMC,",7))return;
 checksum=strchr(line,'*');
 if(!checksum||strlen(checksum)!=3)return;
 high=hex_digit(checksum[1]>='A'&&checksum[1]<='F'?checksum[1]+32:checksum[1]);
 low=hex_digit(checksum[2]>='A'&&checksum[2]<='F'?checksum[2]+32:checksum[2]);
 if(high<0||low<0)return;
 for(p=line+1;p<checksum;p++)xor^=(unsigned char)*p;
 if(xor!=(unsigned int)(high*16+low))return;
 *checksum=0;rest=line;
 for(i=0;i<10;i++){fields[i]=strsep(&rest,",");if(!fields[i])return;}
 if(!strcmp(fields[2],"V")){gps_valid=0;dirty=1;return;}
 if(strcmp(fields[2],"A")||strlen(fields[1])<6||
    !gps_coord(fields[3],fields[4],90,&next.latitude)||
    !gps_coord(fields[5],fields[6],180,&next.longitude))return;
 hh=gps_decimal(fields[1],2);mm=gps_decimal(fields[1]+2,2);ss=gps_decimal(fields[1]+4,2);
 if(hh<0||hh>23||mm<0||mm>59||ss<0||ss>60)return;
 if(fields[1][6]){
  if(fields[1][6]!='.'||!fields[1][7])return;
  for(p=fields[1]+7;*p;p++)if(*p<'0'||*p>'9')return;
 }
 day=strlen(fields[9])==6?gps_decimal(fields[9],6):-1;
 next.utc=hh*10000+mm*100+ss;next.day=day;
 next.at=gps_fix.at&&gps_fix.utc==next.utc&&gps_fix.day==next.day?gps_fix.at:now;
 gps_fix=next;gps_valid=1;dirty=1;
}
static void gps_feed(const char *data,size_t size,double now){
 size_t i;
 for(i=0;i<size;i++){
  char ch=data[i];
  if(ch=='$'){gps_line[0]=ch;gps_used=1;}
  else if(gps_used&&(ch=='\n'||ch=='\r')){gps_line[gps_used]=0;gps_sentence(gps_line,now);gps_used=0;}
  else if(gps_used){
   if(gps_used+1<sizeof gps_line&&ch>=32&&ch<127)gps_line[gps_used++]=ch;
   else gps_used=0;
  }
 }
}
static void gps_cleanup_paths(void){
 if(gps_fd>=0)close(gps_fd);
 gps_fd=-1;
 if(gps_owned_pipe)unlink(GPS_PIPE);
 if(gps_owned_link)unlink(GPS_DEVICE);
 if(gps_owned_runtime){
  unlink(GPS_RUNTIME "/gltt.pid");
  unlink(GPS_RUNTIME "/gltime");
  unlink(GPS_RUNTIME "/gldutycycle");
  rmdir(GPS_RUNTIME);
 }
 gps_owned_pipe=gps_owned_link=gps_owned_runtime=0;
}
static int gps_helper_running(void){
 DIR *proc=opendir("/proc");
 struct dirent *entry;
 int found=0;
 if(!proc)return 1;
 while((entry=readdir(proc))){
  char path[64],line[160];
  FILE *f;
  if(!entry->d_name[0]||strspn(entry->d_name,"0123456789")!=strlen(entry->d_name)||strlen(entry->d_name)>12)continue;
  snprintf(path,sizeof path,"/proc/%s/stat",entry->d_name);
  f=fopen(path,"r");if(!f)continue;
  if(fgets(line,sizeof line,f)&&strstr(line," (gltt) ")&&!strstr(line," (gltt) Z "))found=1;
  fclose(f);
  if(found)break;
 }
 closedir(proc);
 return found;
}
static int gps_read_setting(const char *path,char *value){
 FILE *f=fopen(path,"r");
 int got;
 if(!f)return 0;
 got=fscanf(f,"%31s",value);
 fclose(f);
 return got==1;
}
static int gps_start(void){
 struct stat target,existing;
 char type[32],name[32],path[48];
 const char *receiver;
 if(access(GPS_HELPER,X_OK)||!gps_read_setting("/proc/barcelona/gpstype",type)||
    !gps_read_setting("/proc/barcelona/gpsdev",name))return 0;
 if(!strcmp(type,"128"))receiver="HH_4L";
 else if(!strcmp(type,"129"))receiver="HH_4L_INT_ON";
 else return 0;
 if(strspn(name,"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-")!=strlen(name))return 0;
 snprintf(path,sizeof path,"/dev/%s",name);
 if(stat(path,&target)||!S_ISCHR(target.st_mode)||gps_helper_running())return 0;
 if(lstat(GPS_PIPE,&existing)){
  if(errno!=ENOENT||mkfifo(GPS_PIPE,0600))return 0;
  gps_owned_pipe=1;
 }else if(!S_ISFIFO(existing.st_mode))return 0;
 if(lstat(GPS_DEVICE,&existing)){
  if(errno!=ENOENT||symlink(path,GPS_DEVICE))goto fail;
  gps_owned_link=1;
 }else if(stat(GPS_DEVICE,&existing)||!S_ISCHR(existing.st_mode)||existing.st_rdev!=target.st_rdev)goto fail;
 if(!mkdir(GPS_RUNTIME,0700))gps_owned_runtime=1;
 else if(errno!=EEXIST||lstat(GPS_RUNTIME,&existing)||!S_ISDIR(existing.st_mode))goto fail;
 gps_fd=open(GPS_PIPE,O_RDONLY|O_NONBLOCK);
 if(gps_fd<0)goto fail;
 gps_pid=fork();
 if(gps_pid<0)goto fail;
 if(!gps_pid){
  int fd;
  long maxfd=sysconf(_SC_OPEN_MAX);
  if(maxfd<0||maxfd>4096)maxfd=4096;
  setpgid(0,0);
  for(fd=3;fd<maxfd;fd++)close(fd);
  fd=open("/dev/null",O_RDWR);
  if(fd>=0){dup2(fd,0);dup2(fd,1);dup2(fd,2);if(fd>2)close(fd);}
  setenv("LD_LIBRARY_PATH","/mnt/sdcard/opentom/lib",1);
  execl(GPS_HELPER,"gltt","-baud","115200","-periodic","2000","-fix_start","normal","-rftype",receiver,(char*)NULL);
  _exit(1);
 }
 setpgid(gps_pid,gps_pid);
 return 1;
fail:
 gps_cleanup_paths();return 0;
}
static void gps_open_page(void){
 gps_wanted=1;gps_used=0;gps_valid=0;
 gps_status="Waiting for GPS fix...";
}
static void gps_close_page(void){
 gps_wanted=0;gps_valid=0;gps_used=0;
 if(gps_pid>0){kill(-gps_pid,SIGTERM);kill(gps_pid,SIGTERM);gps_stop_by=mono()+1;}
 else gps_cleanup_paths();
}
static void gps_step(double now){
 int requested=gps_wanted;
 if(gps_fix.at&&now-gps_fix.at>=300){memset(&gps_fix,0,sizeof gps_fix);gps_valid=0;dirty=1;}
 if(gps_pid>0){
  if(gps_stop_by&&now>=gps_stop_by){kill(-gps_pid,SIGKILL);kill(gps_pid,SIGKILL);}
  if(waitpid(gps_pid,NULL,WNOHANG)==gps_pid){
   gps_pid=-1;gps_cleanup_paths();
   if(!gps_stop_by&&requested){gps_status="GPS helper stopped";gps_wanted=0;gps_valid=0;dirty=1;}
   gps_stop_by=0;
  }
 }
 if(!gps_wanted)return;
 if(gps_pid<0){
  if(!gps_start()){gps_status="GPS receiver unavailable or busy";gps_wanted=0;dirty=1;}
  return;
 }
 if(!gps_stop_by&&gps_fd>=0){
  char data[512];
  ssize_t size=read(gps_fd,data,sizeof data);
  if(size>0)gps_feed(data,(size_t)size,now);
 }
}
static void gps_widget_label(int kind,char *value,size_t size){
 double age=mono()-gps_fix.at;
 if(!gps_fix.at||age>=300){snprintf(value,size,"Open GPS");return;}
 if(kind==6)snprintf(value,size,"%.2f,%.2f",gps_fix.latitude,gps_fix.longitude);
 else snprintf(value,size,"Last UTC %02d:%02d",gps_fix.utc/10000,gps_fix.utc/100%100);
}
static void gps_shutdown(void){
 gps_close_page();
 if(gps_pid>0){
  kill(-gps_pid,SIGKILL);kill(gps_pid,SIGKILL);
  while(waitpid(gps_pid,NULL,0)<0&&errno==EINTR){}
  gps_pid=-1;
 }
 gps_cleanup_paths();
}
static void gps_draw(void){
 char value[64];
 uint16_t fg=theme_color(theme.foreground),muted=theme_color(theme.muted);
 int age=gps_fix.at?(int)(mono()-gps_fix.at):-1;
 center(20,"GPS",3,fg);
 if(age<0)center(97,gps_status,1,muted);
 else{
  center(62,gps_valid&&age<10?"GPS fix":"Last fix / stale",1,muted);
  snprintf(value,sizeof value,"%.5f, %.5f",gps_fix.latitude,gps_fix.longitude);
  center(90,value,2,fg);
  snprintf(value,sizeof value,"UTC %02d:%02d:%02d",gps_fix.utc/10000,gps_fix.utc/100%100,gps_fix.utc%100);
  center(142,value,2,fg);
  snprintf(value,sizeof value,"Fix received %ds ago",age);
  center(182,value,1,muted);
 }
 center(220,gps_wanted?"Hold to close GPS":"Power: retry  /  Hold: back",1,muted);
}
