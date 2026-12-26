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
