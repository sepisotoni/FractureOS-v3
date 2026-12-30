/* The card marker is a local UI opt-in. The verified USB launcher owns the trial. */
static const char *developer_marker_path="/mnt/sdcard/fracture-dev.enable";
static const char *developer_usb_dir="/tmp/fracture-usb-menu";
enum {USB_MENU_IDLE, USB_MENU_READY, USB_MENU_STARTING, USB_MENU_ACTIVE, USB_MENU_RESTORING, USB_MENU_RECOVERY};

static int developer_enabled(void){
 char line[32];
 int enabled;
 FILE *fp=fopen(developer_marker_path,"r");
 if(!fp)return 0;
 enabled=fgets(line,sizeof line,fp)&&
  (!strcmp(line,"FRACTURE-DEV-V1\n")||!strcmp(line,"FRACTURE-DEV-V1\r\n")||!strcmp(line,"FRACTURE-DEV-V1"))&&
  fgetc(fp)==EOF&&!ferror(fp);
 fclose(fp);
 return enabled;
}
static int developer_usb_phase(void){
 char path[128],phase[16];
 int result=USB_MENU_IDLE;
 FILE *fp;
 snprintf(path,sizeof path,"%s/phase",developer_usb_dir);
 fp=fopen(path,"r");
 if(!fp)return result;
 if(fgets(phase,sizeof phase,fp)){
  if(!strcmp(phase,"ready\n"))result=USB_MENU_READY;
  else if(!strcmp(phase,"starting\n"))result=USB_MENU_STARTING;
  else if(!strcmp(phase,"active\n"))result=USB_MENU_ACTIVE;
  else if(!strcmp(phase,"restoring\n"))result=USB_MENU_RESTORING;
  else if(!strcmp(phase,"recovery\n"))result=USB_MENU_RECOVERY;
 }
 fclose(fp);
 return result;
}
static int developer_usb_request(const char *action){
 char path[128];
 int fd;
 snprintf(path,sizeof path,"%s/%s",developer_usb_dir,action);
 fd=open(path,O_WRONLY|O_CREAT|O_EXCL,0600);
 if(fd<0)return errno==EEXIST;
 return close(fd)==0;
}

/* Direct start: the release slot's usb-start.sh stages and runs the USB kit.
 * It keeps running after this returns; the phase file reports its progress. */
static pid_t developer_usb_pid;
static int developer_usb_failed;
static int developer_usb_kit(char *path,size_t cap){
 snprintf(path,cap,"%s/../usb-start.sh",assets_path);
 return access(path,R_OK)==0;
}
static int developer_usb_launch(void){
 char path[768];
 pid_t pid;
 int fd;
 if(developer_usb_pid>0)return 1;
 if(!developer_usb_kit(path,sizeof path))return 0;
 developer_usb_failed=0;
 pid=fork();
 if(pid<0)return 0;
 if(!pid){
  fd=open("/tmp/fracture-winusb.log",O_WRONLY|O_CREAT|O_TRUNC,0600);
  if(fd>=0){dup2(fd,1);dup2(fd,2);}
  for(fd=3;fd<1024;fd++)close(fd);
  execl("/bin/sh","/bin/sh",path,(char *)NULL);
  _exit(127);
 }
 developer_usb_pid=pid;
 return 1;
}
static void developer_usb_reap(void){
 int status=0;
 pid_t result;
 if(developer_usb_pid<=0)return;
 result=waitpid(developer_usb_pid,&status,WNOHANG);
 if(result==developer_usb_pid)developer_usb_failed=!WIFEXITED(status)||WEXITSTATUS(status)!=0;
 else if(!(result<0&&errno==ECHILD))return;
 developer_usb_pid=0;
 dirty=1;
}
