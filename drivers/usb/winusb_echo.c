/* Experimental WinUSB echo probe. No installation or device configuration. */
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <setupapi.h>
#include <winusb.h>
#include <usb.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static const GUID interface_guid = {0xf232e7cd,0x4322,0x47c6,{0xb1,0x84,0x1e,0x57,0xb4,0x1c,0x6d,0x09}};

static int check_echo(WINUSB_INTERFACE_HANDLE usb, unsigned size)
{
    UCHAR sent[256], received[256];
    ULONG n = 0, offset = 0;
    unsigned i;
    for (i = 0; i < size; ++i) sent[i] = (UCHAR)((i * 37 + size) & 255);
    while (offset < size) {
        ULONG chunk = size - offset > 64 ? 64 : size - offset;
        ULONG read_offset = 0;
        if (!WinUsb_WritePipe(usb, 0x01, sent + offset, chunk, &n, NULL) || n != chunk) {
            fprintf(stderr, "Bulk write failed or was incomplete (Win32 %lu).\n", (unsigned long)GetLastError());
            return 0;
        }
        while (read_offset < chunk) {
            if (!WinUsb_ReadPipe(usb, 0x82, received + offset + read_offset,
                                 chunk - read_offset, &n, NULL) || !n) {
                fprintf(stderr, "Bulk read failed or returned no data (Win32 %lu).\n", (unsigned long)GetLastError());
                return 0;
            }
            read_offset += n;
        }
        offset += chunk;
    }
    return memcmp(sent, received, size) == 0;
}

int main(int argc, char **argv)
{
    HDEVINFO list = INVALID_HANDLE_VALUE;
    SP_DEVICE_INTERFACE_DATA entry;
    SP_DEVICE_INTERFACE_DETAIL_DATA_W *detail = NULL;
    HANDLE device = INVALID_HANDLE_VALUE;
    WINUSB_INTERFACE_HANDLE usb = NULL;
    USB_DEVICE_DESCRIPTOR descriptor;
    USB_INTERFACE_DESCRIPTOR iface;
    WINUSB_PIPE_INFORMATION pipe;
    ULONG needed = 0, count = 0, timeout = 3000;
    unsigned long vendor, product;
    char *end;
    int result = 1, seen_out = 0, seen_in = 0;
    unsigned i;
    const unsigned sizes[] = {1, 31, 63, 64, 65, 128, 256};
    if (argc != 3) {
        fprintf(stderr, "Usage: %s VENDOR_ID PRODUCT_ID\n", argv[0]);
        return 2;
    }
    vendor = strtoul(argv[1], &end, 0);
    if (!argv[1][0] || *end || !vendor || vendor > 65535) return 2;
    product = strtoul(argv[2], &end, 0);
    if (!argv[2][0] || *end || !product || product > 65535) return 2;
    list = SetupDiGetClassDevsW(&interface_guid, NULL, NULL, DIGCF_PRESENT | DIGCF_DEVICEINTERFACE);
    if (list == INVALID_HANDLE_VALUE) goto failed;
    memset(&entry, 0, sizeof entry);
    entry.cbSize = sizeof entry;
    if (!SetupDiEnumDeviceInterfaces(list, NULL, &interface_guid, 0, &entry)) goto failed;
    SetupDiGetDeviceInterfaceDetailW(list, &entry, NULL, 0, &needed, NULL);
    if (needed < sizeof *detail || needed > 65536) goto failed;
    detail = (SP_DEVICE_INTERFACE_DETAIL_DATA_W*)malloc(needed);
    if (!detail) goto failed;
    detail->cbSize = sizeof *detail;
    if (!SetupDiGetDeviceInterfaceDetailW(list, &entry, detail, needed, NULL, NULL)) goto failed;
    device = CreateFileW(detail->DevicePath, GENERIC_READ | GENERIC_WRITE,
                         FILE_SHARE_READ | FILE_SHARE_WRITE, NULL, OPEN_EXISTING,
                         FILE_ATTRIBUTE_NORMAL | FILE_FLAG_OVERLAPPED, NULL);
    if (device == INVALID_HANDLE_VALUE || !WinUsb_Initialize(device, &usb)) goto failed;
    if (!WinUsb_GetDescriptor(usb, USB_DEVICE_DESCRIPTOR_TYPE, 0, 0, (PUCHAR)&descriptor, sizeof descriptor, &count) ||
        count != sizeof descriptor || descriptor.idVendor != vendor || descriptor.idProduct != product) {
        fprintf(stderr, "USB identity does not match the explicitly supplied IDs.\n");
        goto cleanup;
    }
    if (!WinUsb_QueryInterfaceSettings(usb, 0, &iface)) goto failed;
    for (i = 0; i < iface.bNumEndpoints; ++i) {
        if (!WinUsb_QueryPipe(usb, 0, (UCHAR)i, &pipe)) goto failed;
        if (pipe.PipeType == UsbdPipeTypeBulk && pipe.MaximumPacketSize == 64) {
            if (pipe.PipeId == 0x01) seen_out = 1;
            if (pipe.PipeId == 0x82) seen_in = 1;
        }
    }
    if (!seen_out || !seen_in) { fprintf(stderr, "Expected 64-byte bulk endpoints were not found.\n"); goto cleanup; }
    if (!WinUsb_SetPipePolicy(usb, 0x01, PIPE_TRANSFER_TIMEOUT, sizeof timeout, &timeout) ||
        !WinUsb_SetPipePolicy(usb, 0x82, PIPE_TRANSFER_TIMEOUT, sizeof timeout, &timeout)) goto failed;
    for (i = 0; i < sizeof sizes / sizeof sizes[0]; ++i) {
        if (!check_echo(usb, sizes[i])) { fprintf(stderr, "Echo failed at %u bytes.\n", sizes[i]); goto cleanup; }
        printf("PASS %u-byte echo\n", sizes[i]);
    }
    result = 0;
    goto cleanup;
failed:
    fprintf(stderr, "WinUSB setup failed (Win32 %lu).\n", (unsigned long)GetLastError());
cleanup:
    if (usb) WinUsb_Free(usb);
    if (device != INVALID_HANDLE_VALUE) CloseHandle(device);
    free(detail);
    if (list != INVALID_HANDLE_VALUE) SetupDiDestroyDeviceInfoList(list);
    return result;
}
